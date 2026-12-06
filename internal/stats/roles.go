package stats

import (
	"cmp"
	"context"
	"database/sql"
	"math"
	"slices"
	"strings"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// The player page at a role (docs/players.md, Per-role views): the card with
// its headline tiles and recent form, and the champion table.

// Card is the JSON body of GET /api/players/{id}/card, and the player
// page's card: cards.Card, then what the page shows beside it at the
// card's role.
//
//	"headlines": {"ranked": [Headline], "league": [Headline]},   // [] when the view has no game there
//	"form": Form | null,                                         // ranked only
//	"byLength": ByLength | null                                  // ranked only
type Card struct {
	cards.Card
	Headlines Headlines `json:"headlines"`
	Form      *Form     `json:"form"`
	ByLength  *ByLength `json:"byLength"`
}

// Performance by game length (docs/players.md, Stats views, phase 4 — item
// 7): ranked only, the role's games in length buckets, each with its win
// rate and the role's first ranked headline tile over them. Shown from
// formMinGames games at the role, like the recent form.
//
//	{"tile": {"key": "csPerMin", "unit": "perMin", "agg": "median"}, "buckets": [
//	  {"from": 0, "to": 25, "games": 12, "winRate": 58.3, "value": 8.1}, … {"from": 35, "to": null, …}]}
type ByLength struct {
	Tile    LengthTile     `json:"tile"`
	Buckets []LengthBucket `json:"buckets"`
}

type LengthTile struct {
	Key  string `json:"key"`
	Unit string `json:"unit"`
	Agg  string `json:"agg"`
}

// LengthBucket is the games from From (inclusive) to To (exclusive) minutes;
// To nil: open-ended. WinRate and Value are nil with no game, Value also
// when no game there knows the tile.
type LengthBucket struct {
	From    int      `json:"from"`
	To      *int     `json:"to"`
	Games   int      `json:"games"`
	WinRate *float64 `json:"winRate"`
	Value   *float64 `json:"value"`
}

// lengthEdges are the buckets' lower bounds in minutes: under 25, 25–30,
// 30–35, 35 and over.
var lengthEdges = []int{0, 25, 30, 35}

// byLength is the ByLength of games, the card queue's at the role p; nil
// under formMinGames of them.
func byLength(games []game, p league.Position) *ByLength {
	if len(games) < formMinGames {
		return nil
	}
	tiles := cards.HeadlineTiles(cards.ViewRanked, p)
	if len(tiles) == 0 {
		return nil
	}
	s, ok := statFor(tiles[0])
	if !ok {
		return nil
	}
	out := &ByLength{Tile: LengthTile{Key: tiles[0], Unit: s.unit, Agg: s.label(true)}}
	for i, from := range lengthEdges {
		b := LengthBucket{From: from}
		to := math.MaxInt
		if i+1 < len(lengthEdges) {
			to = lengthEdges[i+1]
			b.To = &to
		}
		var in []game
		for _, g := range games {
			if g.minutes >= float64(from) && g.minutes < float64(to) {
				in = append(in, g)
			}
		}
		b.Games = len(in)
		if len(in) > 0 {
			b.WinRate, b.Value = winRate(in), valueOf(s, in, true)
		}
		out.Buckets = append(out.Buckets, b)
	}
	return out
}

// Headlines are each view's headline tiles at the card's position
// (cards.HeadlineTiles), over the games behind its radar series.
type Headlines struct {
	Ranked []Headline `json:"ranked"`
	League []Headline `json:"league"`
}

// Headline is one headline tile: the stat as the details panel computes it
// (key: a radar metric or details stat key), its value null under the
// view's minimum known games (cards.MinRoleGames: ranked 15, championship
// 1), the games that know it, the reference at the position (ranked: the
// lobby's typical value; championship: the league's mean, from 3 players)
// and whether the sample is small (cards.SmallSample).
//
//	{"key": "csPerMin", "value": 8.3 | null, "unit": "perMin", "agg": "median",
//	 "games": 87, "reference": 7.2 | null, "small": false}
type Headline struct {
	Key       string   `json:"key"`
	Value     *float64 `json:"value"`
	Unit      string   `json:"unit"`
	Agg       string   `json:"agg"`
	Games     int      `json:"games"`
	Reference *float64 `json:"reference"`
	Small     bool     `json:"small"`
}

// Recent form (docs/players.md, Per-role views): ranked only.
const (
	formRecent   = 20 // the latest games it compares with the season
	formMinGames = 40 // games at the role from which it shows
)

// Form compares a role's latest ranked games with every one there this
// season, the card queue's: win rate, KDA, kill participation and the
// role's first ranked headline tile not among them. A neutral comparison:
// the page shows the difference, never a verdict.
//
//	{"recent": 20, "games": 87, "blocks": [
//	  {"key": "winRate", "unit": "percent", "agg": "rate", "recent": 55.0, "season": 51.7}]}
type Form struct {
	Recent int         `json:"recent"`
	Games  int         `json:"games"`
	Blocks []FormBlock `json:"blocks"`
}

// FormBlock is one stat over the latest games and over the season; null
// when no game knows it.
type FormBlock struct {
	Key    string   `json:"key"`
	Unit   string   `json:"unit"`
	Agg    string   `json:"agg"`
	Recent *float64 `json:"recent"`
	Season *float64 `json:"season"`
}

// BuildCard returns a player's card at a role ("" for each view's own
// position: cards.Build) with each view's headline tiles there and the
// ranked recent form. Like the details, it first derives the player's
// games not derived yet, for at most detailsSyncTime. A role a view does
// not offer is no error here: its tiles read what the games hold.
func BuildCard(ctx context.Context, db *sql.DB, playerID int64, role league.Position) (Card, error) {
	card, err := cards.Build(ctx, db, playerID, role)
	if err != nil {
		return Card{}, err
	}
	puuid, err := syncPlayer(ctx, db, playerID)
	if err != nil {
		return Card{}, err
	}
	out := Card{Card: card, Headlines: Headlines{Ranked: []Headline{}, League: []Headline{}}}
	if role == cards.RoleAll {
		return out, nil // the overall role has no tiles, form or length table: those read one lane
	}
	for _, view := range []View{Ranked, League} {
		v, err := viewOf(ctx, db, card, puuid, view, role)
		if err != nil {
			return Card{}, err
		}
		position := league.Position(deref(v.details.Position))
		if v.details.Status != StatusOK || position == "" || len(v.games) == 0 {
			continue
		}
		if view == League {
			out.Headlines.League = v.headlines(position)
			continue
		}
		out.Headlines.Ranked = v.headlines(position)
		out.Form = recentForm(gamesAt(v.all, position), position)
		out.ByLength = byLength(gamesAt(v.all, position), position)
	}
	return out, nil
}

// headlines are the view's headline tiles at p over its games.
func (v viewGames) headlines(p league.Position) []Headline {
	view, ranked := cards.View(v.details.View), v.details.View == Ranked
	ref := v.refs(p)
	out := []Headline{}
	for _, key := range cards.HeadlineTiles(view, p) {
		s, ok := statFor(key)
		if !ok {
			continue // never: every tile is in the catalog (TestHeadlineTilesInCatalog)
		}
		h := Headline{Key: key, Unit: s.unit, Agg: s.label(ranked), Small: true}
		if st, ok := s.line(v.games, ranked, ref); ok {
			h.Games, h.Reference, h.Small = st.Games, st.Reference, cards.SmallSample(view, st.Games)
			if st.Games >= cards.MinRoleGames(view) {
				h.Value = &st.Value
			}
		}
		out = append(out, h)
	}
	return out
}

// recentForm is the Form of games, the card queue's at the role p; nil
// under formMinGames of them.
func recentForm(games []game, p league.Position) *Form {
	if len(games) < formMinGames {
		return nil
	}
	recent := slices.SortedStableFunc(slices.Values(games), func(a, b game) int { return strings.Compare(b.start, a.start) })
	recent = recent[:formRecent]
	f := &Form{Recent: len(recent), Games: len(games), Blocks: []FormBlock{
		{Key: "winRate", Unit: unitPercent, Agg: "rate", Recent: winRate(recent), Season: winRate(games)},
	}}
	keys, tiles := []string{"kda", "killParticipation"}, cards.HeadlineTiles(cards.ViewRanked, p)
	if i := slices.IndexFunc(tiles, func(k string) bool { return !slices.Contains(keys, k) }); i >= 0 {
		keys = append(keys, tiles[i])
	}
	for _, key := range keys {
		s, _ := statFor(key)
		f.Blocks = append(f.Blocks, FormBlock{Key: key, Unit: s.unit, Agg: s.label(true),
			Recent: valueOf(s, recent, true), Season: valueOf(s, games, true)})
	}
	return f
}

// winRate is the percent of the games won, with one decimal.
func winRate(games []game) *float64 {
	wins := 0
	for _, g := range games {
		if g.win {
			wins++
		}
	}
	return ptr(round(100*float64(wins)/float64(len(games)), 1))
}

// valueOf is s over the games as the panel rounds it; nil when no game
// knows it.
func valueOf(s stat, games []game, ranked bool) *float64 {
	v, _, n := s.aggregate(games, ranked)
	if n == 0 {
		return nil
	}
	return ptr(s.rounded(v))
}

// ChampionTable is the JSON body of GET /api/players/{id}/champions: the
// view's champions at one position, the role or the view's own, most played
// first, then by name. A row with minChampionGames games or more sets the
// details' champion filter at that position (ranked 10, championship 1).
//
//	{"view": "ranked", "status": "ok" | "no_riot_account" | "no_games", "queue": "solo" | null,
//	 "position": "mid" | null, "games": 87, "minChampionGames": 10, "champions": [ChampionRow]}
type ChampionTable struct {
	View             View          `json:"view"`
	Status           string        `json:"status"`
	Queue            *string       `json:"queue"`
	Position         *string       `json:"position"`
	Games            int           `json:"games"`
	MinChampionGames int           `json:"minChampionGames"`
	Champions        []ChampionRow `json:"champions"`
}

// ChampionRow is one champion's games at the position: games, wins, and its
// typical values as the details panel computes them (ranked median,
// championship mean; KDA a ratio of totals; laningLead the percent of games
// leaving lane ahead); null when no game knows one.
type ChampionRow struct {
	cards.Champion
	Games             int      `json:"games"`
	Wins              int      `json:"wins"`
	KDA               *float64 `json:"kda"`
	CSPerMin          *float64 `json:"csPerMin"`
	DamagePerMin      *float64 `json:"damagePerMin"`
	KillParticipation *float64 `json:"killParticipation"`
	LaningLead        *float64 `json:"laningLead"`
}

// BuildChampions returns a player's champion table in view at a role (""
// for the view's own position); ErrTooFewRoleGames for a role the view
// does not offer.
func BuildChampions(ctx context.Context, db *sql.DB, playerID int64, view View, role league.Position) (ChampionTable, error) {
	v, err := loadView(ctx, db, playerID, view, role)
	if err != nil {
		return ChampionTable{}, err
	}
	d := v.details
	t := ChampionTable{View: view, Status: d.Status, Queue: d.Queue, Position: d.Position,
		MinChampionGames: view.minChampionGames(), Champions: []ChampionRow{}}
	games := gamesAt(v.all, league.Position(deref(d.Position)))
	if t.Games = len(games); t.Status == StatusOK && t.Games == 0 {
		t.Status = StatusNoGames
	}
	if t.Status != StatusOK {
		return t, nil
	}
	ranked := view == Ranked
	column := func(key string, games []game) *float64 {
		s, _ := statFor(key)
		return valueOf(s, games, ranked)
	}
	var order []cards.Champion
	byChampion := map[cards.Champion][]game{}
	for _, g := range games {
		if _, seen := byChampion[g.champion]; !seen {
			order = append(order, g.champion)
		}
		byChampion[g.champion] = append(byChampion[g.champion], g)
	}
	for _, c := range order {
		gs := byChampion[c]
		r := ChampionRow{Champion: c, Games: len(gs), KDA: column("kda", gs), CSPerMin: column("csPerMin", gs),
			DamagePerMin: column("damagePerMin", gs), KillParticipation: column("killParticipation", gs),
			LaningLead: column("laningLead", gs)}
		for _, g := range gs {
			if g.win {
				r.Wins++
			}
		}
		t.Champions = append(t.Champions, r)
	}
	slices.SortFunc(t.Champions, func(a, b ChampionRow) int {
		return cmp.Or(cmp.Compare(b.Games, a.Games), strings.Compare(a.Name, b.Name))
	})
	return t, nil
}
