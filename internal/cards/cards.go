// Package cards builds player cards from stored ranked games and the
// season's championship games: front stats, the Nota Rakuzan, the two
// radar series, top champions and positive highlights. Spec:
// docs/league_rules.md (Player cards); formulas: docs/riot_data.md (Card
// formulas, Card scoring v2).
package cards

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// ErrPlayerNotFound means no player has the requested id.
var ErrPlayerNotFound = errors.New("player not found")

const (
	// minGames is the fewest usable games for a queue, and for a ranked
	// metric's known values, to count; below it a ranked axis has not enough
	// data. With this many games at a lane, the ranked axes use only those.
	minGames = 15

	highlightAxis            = 80 // axis value
	highlightChampionGames   = 10 // games on the champion
	highlightChampionWinRate = 60 // percent
	topChampions             = 3
)

type Status string

const (
	StatusOK            Status = "ok"
	StatusNoRiotAccount Status = "no_riot_account"
	StatusNotEnoughData Status = "not_enough_data"
)

// Card is the JSON body of GET /api/players/{id}/card (v2), mirrored by
// web/src: docs/players.md has the shape. Rates are percentages with one
// decimal; null means unknown.
//
// status is about ranked data only. position is the roster position when
// it is a lane, else the most frequent one in the card's games. queue is
// null only without a Riot account; games counts its usable games.
// overall is the Nota Rakuzan, from championship games only. axes holds the
// two radar series on one scale: ranked (null without a Riot account) and
// league (null with no championship game this season).
type Card struct {
	Status       Status          `json:"status"`
	Player       Player          `json:"player"`
	Queue        *string         `json:"queue"`
	Games        int             `json:"games"`
	Rank         *Rank           `json:"rank"`
	Stats        Stats           `json:"stats"`
	MainChampion *Champion       `json:"mainChampion"`
	Overall      Overall         `json:"overall"`
	Axes         CardAxes        `json:"axes"`
	TopChampions []ChampionStats `json:"topChampions"`
	Highlights   []Highlight     `json:"highlights"`
}

type Player struct {
	ID       int64   `json:"id"`
	Nickname string  `json:"nickname"`
	RiotID   *string `json:"riotId"`
	Position *string `json:"position"`
	Team     *Team   `json:"team"`
}

type Team struct {
	ID        int64  `json:"id"`
	Tag       string `json:"tag"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	TextColor string `json:"textColor"`
}

// Rank is the latest league-v4 snapshot of the card's queue.
type Rank struct {
	Tier     string `json:"tier"`
	Division string `json:"division"`
	LP       int    `json:"lp"`
	Wins     int    `json:"wins"`
	Losses   int    `json:"losses"`
}

type Stats struct {
	KDA      *float64 `json:"kda"`
	CSPerMin *float64 `json:"csPerMin"`
	WinRate  *float64 `json:"winRate"`
}

// Champion is a Data Dragon champion: id is the internal ID used in image
// paths (Wukong is MonkeyKing).
type Champion struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ChampionStats struct {
	Champion
	Games   int     `json:"games"`
	WinRate float64 `json:"winRate"`
	KDA     float64 `json:"kda"`
}

// CardAxes holds the radar's two series and the benchmarks.json version
// behind both.
type CardAxes struct {
	Benchmark string      `json:"benchmark"`
	Ranked    *AxisSeries `json:"ranked"`
	League    *AxisSeries `json:"league"`
}

// View names a radar series.
type View string

const (
	ViewRanked View = "ranked"
	ViewLeague View = "league"
)

// Highlight is a positive fact about the player; never a negative one.
type Highlight struct {
	Kind     string    `json:"kind"` // "axis" | "champion" | "pentakills"
	View     View      `json:"view,omitempty"`
	Axis     Axis      `json:"axis,omitempty"`
	Value    int       `json:"value,omitempty"`
	Champion *Champion `json:"champion,omitempty"`
	Games    int       `json:"games,omitempty"`
	WinRate  float64   `json:"winRate,omitempty"`
	Count    int       `json:"count,omitempty"`
}

// queue is a ranked queue a card can use.
type queue struct {
	name      string // card JSON
	id        int    // match-v5 queueId
	queueType string // league-v4 queueType
}

var (
	soloQueue = queue{"solo", riot.QueueRankedSolo, "RANKED_SOLO_5x5"}
	flexQueue = queue{"flex", riot.QueueRankedFlex, "RANKED_FLEX_SR"}
)

// Build returns the card of a player: the ranked series from their own
// games against fixed references, the championship series and the Nota
// Rakuzan from the season's championship games (docs/riot_data.md, Card
// scoring v2). It first derives the stored matches not derived yet (Sync),
// for at most cardSyncTime: past it, the card lacks the games still
// pending.
func Build(ctx context.Context, db *sql.DB, playerID int64) (Card, error) {
	seasonID, err := league.CurrentSeasonID(ctx, db)
	if err != nil && !errors.Is(err, league.ErrNoSeason) {
		return Card{}, err
	}
	self, card, err := loadPlayer(ctx, db, seasonID, playerID)
	if err != nil {
		return Card{}, err
	}
	b := Bench()
	card.Axes.Benchmark = b.Version
	card.TopChampions = []ChampionStats{}
	if self.puuid != "" {
		// Before the championship view: an attached Riot game reads its
		// card_games row.
		if _, err := syncUntil(ctx, db, time.Now().Add(cardSyncTime)); err != nil {
			return Card{}, err
		}
	}
	champ, err := loadChampionship(ctx, db, b, seasonID)
	if err != nil {
		return Card{}, err
	}
	card.Overall, card.Axes.League = champ.overall(playerID), champ.series[playerID]
	if self.puuid == "" {
		card.Status = StatusNoRiotAccount
		card.Highlights = highlights(card.Axes, nil)
		return card, nil
	}
	if err := resolveSubjects(ctx, db, []*subject{self}); err != nil {
		return Card{}, err
	}
	f, champs, err := front(ctx, db, self)
	if err != nil {
		return Card{}, err
	}
	card.Status, card.Queue, card.Rank, card.Stats, card.MainChampion = f.Status, f.Queue, f.Rank, f.Stats, f.MainChampion
	card.Games = self.queueGames(self.queue)
	if f.Position != nil {
		card.Player.Position = f.Position
	}
	rows, err := rankedRows(ctx, db, self.puuid, self.queue)
	if err != nil {
		return Card{}, err
	}
	card.Axes.Ranked = RankedAxes(b, rows, self.position)
	for _, c := range champs[:min(len(champs), topChampions)] {
		card.TopChampions = append(card.TopChampions, c.stats())
	}
	card.Highlights = highlights(card.Axes, champs)
	return card, nil
}

// loadPlayer returns the player as a subject with their roster position,
// and the card with its player filled in.
func loadPlayer(ctx context.Context, db *sql.DB, seasonID, playerID int64) (*subject, Card, error) {
	var (
		card              = Card{Player: Player{ID: playerID}}
		self              = &subject{playerID: playerID}
		gameName, tagLine string
		team              Team
		position          string
	)
	err := db.QueryRowContext(ctx, `
		SELECT nickname, COALESCE(riot_game_name, ''), COALESCE(riot_tag_line, ''), COALESCE(puuid, '')
		FROM players WHERE id = ?`, playerID,
	).Scan(&card.Player.Nickname, &gameName, &tagLine, &self.puuid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, Card{}, ErrPlayerNotFound
	}
	if err != nil {
		return nil, Card{}, fmt.Errorf("load player %d: %w", playerID, err)
	}
	if gameName != "" && tagLine != "" {
		card.Player.RiotID = ptr(gameName + "#" + tagLine)
	}
	err = db.QueryRowContext(ctx, `
		SELECT t.id, t.tag, t.name, t.color, COALESCE(r.position, '')
		FROM roster_entries r JOIN teams t ON t.id = r.team_id
		WHERE r.player_id = ? AND r.status = 'approved' AND t.season_id = ?
		ORDER BY t.id LIMIT 1`, playerID, seasonID,
	).Scan(&team.ID, &team.Tag, &team.Name, &team.Color, &position)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, Card{}, fmt.Errorf("load team of player %d: %w", playerID, err)
	default:
		if team.TextColor, err = league.TagTextColor(team.Color); err != nil {
			return nil, Card{}, err
		}
		card.Player.Team = &team
		self.rosterPosition = league.Position(position)
	}
	if laneIndex(self.rosterPosition) >= 0 {
		card.Player.Position = ptr(position)
	}
	return self, card, nil
}

// subject is a linked player whose card queue and position are resolved
// from their game counts.
type subject struct {
	playerID       int64
	puuid          string
	rosterPosition league.Position // empty when unset

	// games counts usable games by queue id and position ("" for none).
	games map[int]map[league.Position]int

	// Set by resolve.
	queue    queue           // the card queue
	enough   bool            // the card queue has minGames games
	position league.Position // the card position; empty without one
}

// resolve sets the card queue: solo/duo with at least minGames usable
// games, else flex with at least minGames; with neither, enough stays false
// and the queue is the one with more games, solo/duo on a tie. The position
// is the roster position when it is a lane, else the most frequent lane in
// the card queue (the earlier lane on a tie).
func (s *subject) resolve() {
	solo, flex := s.queueGames(soloQueue), s.queueGames(flexQueue)
	switch {
	case solo >= minGames:
		s.queue, s.enough = soloQueue, true
	case flex >= minGames:
		s.queue, s.enough = flexQueue, true
	case flex > solo:
		s.queue = flexQueue
	default:
		s.queue = soloQueue
	}
	if laneIndex(s.rosterPosition) >= 0 {
		s.position = s.rosterPosition
		return
	}
	best := 0
	for _, l := range lanes {
		if n := s.games[s.queue.id][l.position]; n > best {
			s.position, best = l.position, n
		}
	}
}

func (s *subject) queueGames(q queue) int {
	n := 0
	for _, games := range s.games[q.id] {
		n += games
	}
	return n
}

// resolveSubjects counts each subject's usable games by queue and position,
// then resolves them.
func resolveSubjects(ctx context.Context, db *sql.DB, subjects []*subject) error {
	byPUUID := map[string]*subject{}
	for _, s := range subjects {
		s.games = map[int]map[league.Position]int{soloQueue.id: {}, flexQueue.id: {}}
		byPUUID[s.puuid] = s
	}
	rows, err := db.QueryContext(ctx,
		"SELECT puuid, queue_id, COALESCE(position, ''), COUNT(*)"+cardGames+" GROUP BY puuid, queue_id, position",
		puuidList(subjects))
	if err != nil {
		return fmt.Errorf("count card games: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			puuid    string
			queueID  int
			position league.Position
			games    int
		)
		if err := rows.Scan(&puuid, &queueID, &position, &games); err != nil {
			return err
		}
		byPUUID[puuid].games[queueID][position] = games
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, s := range subjects {
		s.resolve()
	}
	return nil
}

// cardGames filters card_games to the usable solo and flex games of the
// accounts in the JSON array bound to it.
var cardGames = fmt.Sprintf(`
	FROM card_games
	WHERE usable = 1 AND queue_id IN (%d, %d) AND puuid IN (SELECT value FROM json_each(?))`,
	soloQueue.id, flexQueue.id)

// puuidList is the JSON array of the subjects' PUUIDs that cardGames binds.
func puuidList(subjects []*subject) string {
	puuids := make([]string, len(subjects))
	for i, s := range subjects {
		puuids[i] = s.puuid
	}
	list, _ := json.Marshal(puuids) // a []string always marshals
	return string(list)
}

func latestRank(ctx context.Context, db *sql.DB, puuid string, q queue) (*Rank, error) {
	var r Rank
	err := db.QueryRowContext(ctx, `
		SELECT tier, division, league_points, wins, losses FROM rank_snapshots
		WHERE puuid = ? AND queue_type = ?
		ORDER BY taken_at DESC LIMIT 1`, puuid, q.queueType,
	).Scan(&r.Tier, &r.Division, &r.LP, &r.Wins, &r.Losses)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load rank: %w", err)
	}
	return &r, nil
}

// totals sums the front-of-card counts over a set of usable games.
type totals struct {
	games, wins, kills, deaths, assists, cs, pentaKills int
	timePlayed                                          int // seconds
}

func (t *totals) add(o totals) {
	t.games += o.games
	t.wins += o.wins
	t.kills += o.kills
	t.deaths += o.deaths
	t.assists += o.assists
	t.cs += o.cs
	t.pentaKills += o.pentaKills
	t.timePlayed += o.timePlayed
}

// stats are the card's front stats; the win rate comes from the rank
// snapshot, which covers the whole season, when there is one.
func (t totals) stats(rank *Rank) Stats {
	var s Stats
	if t.games > 0 {
		s.KDA = ptr(kda(t.kills, t.deaths, t.assists))
		s.WinRate = ptr(percent(t.wins, t.games))
	}
	if t.timePlayed > 0 {
		s.CSPerMin = ptr(round(float64(t.cs)*60/float64(t.timePlayed), 1))
	}
	if rank != nil && rank.Wins+rank.Losses > 0 {
		s.WinRate = ptr(percent(rank.Wins, rank.Wins+rank.Losses))
	}
	return s
}

// championTotals are a player's totals on one champion.
type championTotals struct {
	Champion
	totals
}

func (c championTotals) stats() ChampionStats {
	return ChampionStats{
		Champion: c.Champion, Games: c.games,
		WinRate: percent(c.wins, c.games), KDA: kda(c.kills, c.deaths, c.assists),
	}
}

// winsMore orders champions by win rate, best first.
func winsMore(a, b championTotals) int { return cmp.Compare(b.wins*a.games, a.wins*b.games) }

// playedChampions returns the totals per champion of puuid's usable games
// in q, most played first, then by win rate.
func playedChampions(ctx context.Context, db *sql.DB, puuid string, q queue) ([]championTotals, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT champion_id, MAX(champion_name), COUNT(*), SUM(win), SUM(kills), SUM(deaths), SUM(assists),
			SUM(cs), SUM(penta_kills), SUM(time_played)
		FROM card_games
		WHERE puuid = ? AND queue_id = ? AND usable = 1
		GROUP BY champion_id`, puuid, q.id)
	if err != nil {
		return nil, fmt.Errorf("load champion totals: %w", err)
	}
	defer rows.Close()
	var out []championTotals
	for rows.Next() {
		var (
			id   int
			name string
			c    championTotals
		)
		if err := rows.Scan(&id, &name, &c.games, &c.wins, &c.kills, &c.deaths, &c.assists,
			&c.cs, &c.pentaKills, &c.timePlayed); err != nil {
			return nil, err
		}
		c.Champion = ChampionOf(id, name)
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b championTotals) int {
		return cmp.Or(cmp.Compare(b.games, a.games), winsMore(a, b), cmp.Compare(a.ID, b.ID))
	})
	return out, rows.Err()
}

// highlights lists positive facts only: axes at highlightAxis or above in
// either series, best first, ranked first on a tie (a championship axis
// only when its sample is not small); up to topChampions champions with
// enough games and a high win rate, best first; pentakills.
func highlights(axes CardAxes, champs []championTotals) []Highlight {
	out := []Highlight{}
	for _, s := range []struct {
		view   View
		series *AxisSeries
	}{{ViewRanked, axes.Ranked}, {ViewLeague, axes.League}} {
		if s.series == nil {
			continue
		}
		for _, a := range Axes {
			v := s.series.Values[a]
			if v != nil && v.Score >= highlightAxis && (s.view == ViewRanked || !v.Small) {
				out = append(out, Highlight{Kind: "axis", View: s.view, Axis: a, Value: v.Score})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Highlight) int { return cmp.Compare(b.Value, a.Value) })
	var good []championTotals
	for _, c := range champs {
		if c.games >= highlightChampionGames && 100*c.wins >= highlightChampionWinRate*c.games {
			good = append(good, c)
		}
	}
	slices.SortStableFunc(good, winsMore)
	for _, c := range good[:min(len(good), topChampions)] {
		s := c.stats()
		out = append(out, Highlight{Kind: "champion", Champion: &s.Champion, Games: s.Games, WinRate: s.WinRate})
	}
	pentaKills := 0
	for _, c := range champs {
		pentaKills += c.pentaKills
	}
	if pentaKills > 0 {
		out = append(out, Highlight{Kind: "pentakills", Count: pentaKills})
	}
	return out
}

// kda is (kills + assists) / deaths, with deaths counted as at least 1.
func kda(kills, deaths, assists int) float64 {
	return round(float64(kills+assists)/float64(max(deaths, 1)), 2)
}

func percent(n, of int) float64 { return round(100*float64(n)/float64(of), 1) }

func round(x float64, places int) float64 {
	scale := math.Pow(10, float64(places))
	return math.Round(x*scale) / scale
}

func ptr[T any](v T) *T { return &v }
