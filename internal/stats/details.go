package stats

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// View is which games a details panel or game list covers.
type View string

const (
	Ranked View = "ranked" // the ranked view's games
	League View = "league" // this season's championship games
)

// Details statuses.
const (
	StatusOK            = "ok"
	StatusNoRiotAccount = "no_riot_account" // the ranked view only
	StatusNoGames       = "no_games"
)

// Details is the JSON body of GET /api/players/{id}/details, mirrored by
// web/src/players/api.ts; shape and rules: docs/players.md (API).
type Details struct {
	View     View            `json:"view"`
	Status   string          `json:"status"`
	Queue    *string         `json:"queue"` // ranked only
	Position *string         `json:"position"`
	Champion *cards.Champion `json:"champion"` // the champion filter; null: every champion
	Games    int             `json:"games"`
	// The view's games and wins per role, top to support (cards.CardRoles).
	Roles     []cards.RoleGames `json:"roles"`
	Benchmark string            `json:"benchmark"`
	Groups    []Group           `json:"groups"`
	Timeline  *TimelineView     `json:"timeline"`
	// The champions the filter offers in the view, most played first: those
	// with at least MinChampionGames of the view's games at the position
	// they were played most at.
	Champions        []ChampionGames `json:"champions"`
	MinChampionGames int             `json:"minChampionGames"`
}

// ChampionGames is a champion the filter offers: the position its numbers
// are measured at, where it was played most in the view, and its games
// there.
type ChampionGames struct {
	cards.Champion
	Position string `json:"position"`
	Games    int    `json:"games"`
}

// Group is a section of the panel with the stats its games know.
type Group struct {
	Key   string `json:"key"`
	Stats []Stat `json:"stats"`
}

// Stat is one line of the panel: the value in its unit, the games behind
// it, and the reference at the position (null when there is none).
type Stat struct {
	Key       string   `json:"key"`
	Agg       string   `json:"agg"`
	Unit      string   `json:"unit"`
	Value     float64  `json:"value"`
	PerGame   *float64 `json:"perGame"` // total stats only
	Games     int      `json:"games"`
	Reference *float64 `json:"reference"`
	Axis      *string  `json:"axis"` // the radar axis it feeds
}

// TimelineView summarizes the timelines behind a view: average gold at
// each minute, average lane differences, early takedowns per game and every
// map point.
type TimelineView struct {
	Games          int            `json:"games"`
	GoldAt         []GoldAt       `json:"goldAt"`
	LaneDiff       []LaneDiffMean `json:"laneDiff"`
	EarlyTakedowns float64        `json:"earlyTakedowns"`
	Points         Points         `json:"points"`
}

type GoldAt struct {
	Minute int     `json:"minute"`
	Value  float64 `json:"value"`
	Games  int     `json:"games"`
}

type LaneDiffMean struct {
	Minute int     `json:"minute"`
	Gold   float64 `json:"gold"`
	CS     float64 `json:"cs"`
	XP     float64 `json:"xp"`
	Level  float64 `json:"level"`
	Games  int     `json:"games"`
}

type Points struct {
	Kills   []Point `json:"kills"`
	Deaths  []Point `json:"deaths"`
	Assists []Point `json:"assists"`
}

// detailsSyncTime bounds the deriving a details or games request does for
// its player (Sync): past it, the games still pending lack their details.
var detailsSyncTime = 2 * time.Second

// ErrInvalidView means a view other than ranked or league.
var ErrInvalidView = errors.New("stats: invalid view")

// ParseView reads a view query value; empty is ranked.
func ParseView(s string) (View, error) {
	switch View(s) {
	case "", Ranked:
		return Ranked, nil
	case League:
		return League, nil
	}
	return "", ErrInvalidView
}

// ErrTooFewChampionGames means a champion filter the view does not offer:
// fewer than its minimum games there, or none at all (an unknown champion).
var ErrTooFewChampionGames = errors.New("stats: too few champion games")

// minChampionGames is the fewest of a view's games a champion needs, at the
// position it was played most at, to be offered by the champion filter
// (docs/players.md, Per-champion view): ranked 10, so a filtered median
// means something; championship any.
func (v View) minChampionGames() int {
	if v == Ranked {
		return 10
	}
	return 1
}

// ErrTooFewRoleGames means a role the view does not offer: fewer games
// there than cards.MinRoleGames while the view has games.
var ErrTooFewRoleGames = errors.New("stats: too few role games")

// BuildDetails returns a player's details panel in view, at a role ("" for
// the view's own position: docs/players.md, Per-role views), over every
// champion's games or, with a champion ID, over that champion's alone at
// the position it was played most at (within the role, the role), beside
// that position's reference. Like the card, it first derives the player's
// games not derived yet, for at most detailsSyncTime.
func BuildDetails(ctx context.Context, db *sql.DB, playerID int64, view View, role league.Position, champion string) (Details, error) {
	v, err := loadView(ctx, db, playerID, view, role)
	if err != nil {
		return Details{}, err
	}
	d := v.details
	d.MinChampionGames = view.minChampionGames()
	offers := champions(v.counted(), d.MinChampionGames)
	d.Champions = make([]ChampionGames, len(offers))
	for i, o := range offers {
		d.Champions[i] = ChampionGames{Champion: o.champion, Position: string(o.position), Games: len(o.games)}
	}
	games, position := v.games, league.Position(deref(d.Position))
	var chosen *offer
	if champion != "" {
		if chosen, err = pick(offers, champion); err != nil {
			return Details{}, err
		}
		games, position = chosen.games, chosen.position
		d.Champion, d.Position = &chosen.champion, ptr(string(position))
	}
	d.Games = len(games)
	if d.Status != StatusOK {
		return d, nil
	}
	if d.Games == 0 {
		d.Status = StatusNoGames
		return d, nil
	}
	d.Groups = buildGroups(games, view == Ranked, v.refs(position))
	var timelines []Timeline
	if view == Ranked {
		if timelines, err = rankedTimelines(ctx, db, v.puuid, v.filter(chosen)); err != nil {
			return Details{}, err
		}
	} else {
		for _, g := range games {
			if g.timeline != nil {
				timelines = append(timelines, *g.timeline)
			}
		}
	}
	d.Timeline = summarize(timelines)
	return d, nil
}

// viewGames is a view before the champion filter: the panel's status,
// queue, position, roles and benchmark, the games behind it, every game of
// the view and the references at a position.
type viewGames struct {
	details Details
	puuid   string          // "" without a Riot account
	role    league.Position // "" for the view's own position
	games   []game          // at the view's position or the role (ranked: every game when the axes count them all)
	all     []game          // the player's games in the view at any position
	refs    func(league.Position) func(stat) *float64
}

// counted is what the champion filter counts: every game of the view, or
// the role's alone.
func (v viewGames) counted() []game {
	if v.role != "" {
		return v.games
	}
	return v.all
}

// filter is what the game list and the timelines keep: the champion
// filter's pick at its position, else the role's games.
func (v viewGames) filter(chosen *offer) filter {
	if chosen != nil {
		return filter{champion: &chosen.key, position: string(chosen.position)}
	}
	return filter{position: string(v.role)}
}

// loadView reads a player's games in view at a role (viewOf), after
// deriving their games not derived yet; ErrTooFewRoleGames when the view
// has games but does not offer the role.
func loadView(ctx context.Context, db *sql.DB, playerID int64, view View, role league.Position) (viewGames, error) {
	card, err := cards.Build(ctx, db, playerID, role) // first: it derives the card_games rows Sync reads
	if err != nil {
		return viewGames{}, err
	}
	puuid, err := syncPlayer(ctx, db, playerID)
	if err != nil {
		return viewGames{}, err
	}
	v, err := viewOf(ctx, db, card, puuid, view, role)
	if err == nil && role != "" && v.details.Status == StatusOK && len(v.all) > 0 &&
		len(v.games) < cards.MinRoleGames(cards.View(view)) {
		err = ErrTooFewRoleGames
	}
	return v, err
}

// viewOf reads the games of a player's view, the card's at the role: ranked,
// the card's axes games among the card queue's, or the role's; league, this
// season's championship games at the league position or the role among
// the season's. puuid is the player's, "" without a Riot account.
func viewOf(ctx context.Context, db *sql.DB, card cards.Card, puuid string, view View, role league.Position) (viewGames, error) {
	v := viewGames{puuid: puuid, role: role,
		details: Details{View: view, Status: StatusOK, Benchmark: card.Axes.Benchmark, Groups: []Group{}}}
	switch view {
	case Ranked:
		v.details.Roles = card.Roles.Ranked
		if v.puuid == "" {
			v.details.Status = StatusNoRiotAccount
			return v, nil
		}
		if card.Axes.Ranked == nil || card.Queue == nil {
			v.details.Status = StatusNoGames
			return v, nil
		}
		v.details.Queue = card.Queue
		queueID := riot.QueueRankedSolo
		if *card.Queue == "flex" {
			queueID = riot.QueueRankedFlex
		}
		all, err := rankedGames(ctx, db, v.puuid, queueID)
		if err != nil {
			return viewGames{}, err
		}
		position, games := role, gamesAt(all, role)
		if role == "" {
			position, games = rankedAxesGames(all, league.Position(deref(card.Player.Position)))
		}
		if v.games = games; position != "" {
			v.details.Position = ptr(string(position))
		}
		v.all = all
		v.refs = func(p league.Position) func(stat) *float64 { return rankedReference(cards.Bench(), p) }
	case League:
		v.details.Roles = card.Roles.League
		position := league.Position(deref(card.Overall.Position)) // the role, or the league position
		if position == "" {
			v.details.Status = StatusNoGames
			return v, nil
		}
		v.details.Position = card.Overall.Position
		seasonID, err := league.CurrentSeasonID(ctx, db)
		if err != nil {
			return viewGames{}, err
		}
		everyone, err := leagueGames(ctx, db, seasonID)
		if err != nil {
			return viewGames{}, err
		}
		for _, g := range everyone {
			if g.player == card.Player.ID {
				v.all = append(v.all, g)
				if g.position == position {
					v.games = append(v.games, g)
				}
			}
		}
		v.refs = func(p league.Position) func(stat) *float64 {
			var at []game
			players := map[int64]bool{}
			for _, g := range everyone {
				if g.position == p {
					at, players[g.player] = append(at, g), true
				}
			}
			return leagueReference(at, len(players))
		}
	}
	return v, nil
}

// syncPlayer returns a player's PUUID ("" without a Riot account) after
// deriving their games not derived yet, for at most detailsSyncTime.
func syncPlayer(ctx context.Context, db *sql.DB, playerID int64) (string, error) {
	puuid, err := playerPUUID(ctx, db, playerID)
	if err != nil || puuid == "" {
		return puuid, err
	}
	_, err = Sync(ctx, db, []string{puuid}, time.Now().Add(detailsSyncTime))
	return puuid, err
}

// offer is a champion the filter offers: its games at the position it was
// played most at, where its numbers are measured.
type offer struct {
	champion cards.Champion
	key      int // its championId, what the queries filter on
	position league.Position
	games    []game
}

// champions groups the games by champion, each at the position it was
// played most at (a tie: the first in roster order), and returns those with
// at least min games there, most played first, then by name. A game
// without a position is left out: a champion is measured at one.
func champions(all []game, min int) []offer {
	type at struct {
		champion cards.Champion
		position league.Position
	}
	games := map[at][]game{}
	for _, g := range all {
		if g.position != "" {
			k := at{g.champion, g.position}
			games[k] = append(games[k], g)
		}
	}
	best := map[cards.Champion]offer{}
	for k, gs := range games {
		b, seen := best[k.champion]
		if !seen || cmp.Or(cmp.Compare(len(gs), len(b.games)),
			cmp.Compare(slices.Index(league.Positions, b.position), slices.Index(league.Positions, k.position))) > 0 {
			best[k.champion] = offer{champion: k.champion, key: gs[0].championKey, position: k.position, games: gs}
		}
	}
	out := []offer{}
	for _, o := range best {
		if len(o.games) >= min {
			out = append(out, o)
		}
	}
	slices.SortFunc(out, func(a, b offer) int {
		return cmp.Or(cmp.Compare(len(b.games), len(a.games)), strings.Compare(a.champion.Name, b.champion.Name))
	})
	return out
}

// pick returns the offer of the champion with Data Dragon ID id;
// ErrTooFewChampionGames when the filter does not offer it.
func pick(offers []offer, id string) (*offer, error) {
	i := slices.IndexFunc(offers, func(o offer) bool { return o.champion.ID == id })
	if i < 0 {
		return nil, ErrTooFewChampionGames
	}
	return &offers[i], nil
}

// buildGroups aggregates every stat over the games, in catalog order; a
// stat no game knows, and a group with no stat, are left out.
func buildGroups(games []game, ranked bool, ref func(stat) *float64) []Group {
	out := []Group{}
	for _, g := range groups {
		var stats []Stat
		for _, s := range g.stats {
			if st, ok := s.line(games, ranked, ref); ok {
				stats = append(stats, st)
			}
		}
		if len(stats) > 0 {
			out = append(out, Group{Key: g.key, Stats: stats})
		}
	}
	return out
}

// roundRef rounds a reference like the value it sits beside: a total's
// reference is a per-game rate, often tiny.
func roundRef(s stat, r float64) float64 {
	if s.agg == aggTotal {
		return round(r, 3)
	}
	return s.rounded(r)
}

// rankedReference is the lobby's typical value at the position in b: a
// radar input's p50 (the mean for a mean or rate), any other stat's
// "details" value, in the stat's unit.
func rankedReference(b *cards.Benchmarks, position league.Position) func(stat) *float64 {
	return func(s stat) *float64 {
		var (
			v  float64
			ok bool
		)
		if m, isMetric := metricOf(s); isMetric && m.Axis != "" {
			if mb := b.Metrics[m.Column]; mb != nil && mb.Positions[position] != nil {
				pb := mb.Positions[position]
				v, ok = pb.P50, true
				if s.agg != aggTyp {
					v = pb.Mean
				}
			}
		} else {
			v, ok = b.Details[s.key][position]
		}
		if !ok {
			return nil
		}
		return ptr(s.scale(v))
	}
}

// leagueReference is the league's mean at the position this season, over
// every player's lines, when 3 or more players have games there.
func leagueReference(everyone []game, players int) func(stat) *float64 {
	if players < minReferencePlayers {
		return func(stat) *float64 { return nil }
	}
	return func(s stat) *float64 {
		v, perGame, n := s.aggregate(everyone, false)
		switch {
		case n == 0:
			return nil
		case perGame != nil:
			return perGame
		}
		return &v
	}
}

// minReferencePlayers is how many players need championship games at a
// position before the league's mean there is a reference.
const minReferencePlayers = 3

// summarize averages the timelines; nil without one.
func summarize(timelines []Timeline) *TimelineView {
	if len(timelines) == 0 {
		return nil
	}
	v := &TimelineView{Games: len(timelines), GoldAt: []GoldAt{}, LaneDiff: []LaneDiffMean{},
		Points: Points{Kills: []Point{}, Deaths: []Point{}, Assists: []Point{}}}
	for i, minute := range goldMinutes {
		var total, n int
		for _, t := range timelines {
			if i < len(t.GoldAt) && t.GoldAt[i] != nil {
				total, n = total+*t.GoldAt[i], n+1
			}
		}
		if n > 0 {
			v.GoldAt = append(v.GoldAt, GoldAt{Minute: minute, Value: round(float64(total)/float64(n), 2), Games: n})
		}
	}
	for i, minute := range laneMinutes {
		var sum LaneDiff
		n := 0
		for _, t := range timelines {
			if i < len(t.Lane) && t.Lane[i] != nil {
				d := t.Lane[i]
				sum = LaneDiff{sum.Gold + d.Gold, sum.CS + d.CS, sum.XP + d.XP, sum.Level + d.Level}
				n++
			}
		}
		if n > 0 {
			mean := func(x int) float64 { return round(float64(x)/float64(n), 2) }
			v.LaneDiff = append(v.LaneDiff, LaneDiffMean{Minute: minute, Gold: mean(sum.Gold), CS: mean(sum.CS),
				XP: mean(sum.XP), Level: mean(sum.Level), Games: n})
		}
	}
	early := 0
	for _, t := range timelines {
		early += t.EarlyTakedowns
		v.Points.Kills = append(v.Points.Kills, t.Kills...)
		v.Points.Deaths = append(v.Points.Deaths, t.Deaths...)
		v.Points.Assists = append(v.Points.Assists, t.Assists...)
	}
	v.EarlyTakedowns = round(float64(early)/float64(len(timelines)), 2)
	return v
}

func playerPUUID(ctx context.Context, db *sql.DB, playerID int64) (string, error) {
	var puuid string
	err := db.QueryRowContext(ctx, `SELECT COALESCE(puuid, '') FROM players WHERE id = ?`, playerID).Scan(&puuid)
	if errors.Is(err, sql.ErrNoRows) {
		return "", cards.ErrPlayerNotFound
	}
	return puuid, err
}

// metricColumns are the stats that read a card_games column, in catalog
// order, with their metrics.
var metricColumns = func() (out []metricColumn) {
	for _, g := range groups {
		for _, s := range g.stats {
			if m, ok := metricOf(s); ok {
				out = append(out, metricColumn{s.key, m})
			}
		}
	}
	return out
}()

type metricColumn struct {
	key    string
	metric cards.Metric
}

// gameColumns selects a Riot game's per-game values from card_games cg,
// card_game_details d and card_timelines t: minutes, the metric columns,
// the details JSON and the timeline JSON.
var gameColumns = func() string {
	cols := []string{"COALESCE(cg.time_played, 0) / 60.0"}
	for _, c := range metricColumns {
		cols = append(cols, "cg."+c.metric.Column)
	}
	return strings.Join(append(cols, "d.stats", "t.data"), ", ")
}()

// gameJoins joins a card_games cg row to its details and timeline rows of
// the current versions.
var gameJoins = fmt.Sprintf(`
	LEFT JOIN card_game_details d ON d.puuid = cg.puuid AND d.match_id = cg.match_id AND d.version = %d
	LEFT JOIN card_timelines t ON t.puuid = cg.puuid AND t.match_id = cg.match_id AND t.version = %d`,
	detailsVersion, timelineVersion)

// scanGame reads the gameColumns of a row, after the columns in head, into
// a game. A metric's value enters only where the card counts it
// (cards.Metric.Counts): a game without a skillshot hit is no precision
// sample, the champion had none to land.
func scanGame(rows *sql.Rows, head ...any) (game, error) {
	var (
		g           game
		metrics     = make([]sql.NullFloat64, len(metricColumns))
		details, tl sql.NullString
	)
	dest := append(head, &g.minutes)
	for i := range metrics {
		dest = append(dest, &metrics[i])
	}
	if err := rows.Scan(append(dest, &details, &tl)...); err != nil {
		return game{}, err
	}
	values, t, err := decodeGame(details, tl)
	if err != nil {
		return game{}, err
	}
	for i, c := range metricColumns {
		if c.metric.Counts(metrics[i]) {
			values[c.key] = metrics[i].Float64
		}
	}
	// Nor is it an early-hits sample: its 0 there says nothing either.
	if _, ok := values[keySkillshotsHit]; !ok {
		delete(values, keyEarlySkillshotsHit)
	}
	if t != nil {
		values[keyEarlyTakedowns] = float64(t.EarlyTakedowns)
	}
	g.values, g.timeline = values, t
	return g, nil
}

// rankedGames returns an account's usable games in a ranked queue, with
// their positions and champions.
func rankedGames(ctx context.Context, db *sql.DB, puuid string, queueID int) ([]game, error) {
	rows, err := db.QueryContext(ctx, `SELECT COALESCE(cg.position, ''), cg.champion_id, cg.champion_name, cg.win,
		rm.game_start, `+gameColumns+` FROM card_games cg JOIN riot_matches rm ON rm.match_id = cg.match_id`+gameJoins+`
		WHERE cg.puuid = ? AND cg.usable = 1 AND cg.queue_id = ?`, puuid, queueID)
	if err != nil {
		return nil, fmt.Errorf("load ranked games: %w", err)
	}
	defer rows.Close()
	var out []game
	for rows.Next() {
		var (
			position league.Position
			key      int
			name     string
			win      bool
			start    string
		)
		g, err := scanGame(rows, &position, &key, &name, &win, &start)
		if err != nil {
			return nil, err
		}
		g.position, g.champion, g.championKey, g.win, g.start = position, cards.ChampionOf(key, name), key, win, start
		out = append(out, g)
	}
	return out, rows.Err()
}

// rankedAxesGames returns the games behind the ranked axes and the position
// whose anchors score them, chosen from all (one read of the card queue's
// games) by the card's own rule, cards.RankedAxes: the games at that
// position, or every game when the axes count them all. Only positions
// choose, so the rows it scores carry no values.
func rankedAxesGames(all []game, cardPosition league.Position) (league.Position, []game) {
	rows := make([]cards.Row, len(all))
	for i, g := range all {
		rows[i] = cards.Row{Position: g.position, Values: make([]sql.NullFloat64, len(cards.Metrics))}
	}
	series := cards.RankedAxes(cards.Bench(), rows, cardPosition)
	position := league.Position(deref(series.Position))
	if series.Games == len(all) {
		return position, all
	}
	return position, gamesAt(all, position)
}

// rankedTimelines returns the timelines of an account's latest usable
// ranked games (solo and flex) that have one and f keeps, newest first.
func rankedTimelines(ctx context.Context, db *sql.DB, puuid string, f filter) ([]Timeline, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT t.data FROM card_games cg
		JOIN riot_matches rm ON rm.match_id = cg.match_id
		JOIN card_timelines t ON t.puuid = cg.puuid AND t.match_id = cg.match_id AND t.version = ?
		WHERE cg.puuid = ? AND cg.usable = 1 AND cg.queue_id IN (?, ?) AND t.data IS NOT NULL`+f.where("cg")+`
		ORDER BY rm.game_start DESC, cg.match_id DESC
		LIMIT ?`, slices.Concat([]any{timelineVersion, puuid, riot.QueueRankedSolo, riot.QueueRankedFlex}, f.args(),
		[]any{latestTimelines})...)
	if err != nil {
		return nil, fmt.Errorf("load timelines: %w", err)
	}
	defer rows.Close()
	var out []Timeline
	for rows.Next() {
		var data sql.NullString
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		_, t, err := decodeGame(sql.NullString{}, data)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// gamesAt returns the games at p; none for no p.
func gamesAt(games []game, p league.Position) []game {
	var out []game
	for _, g := range games {
		if p != "" && g.position == p {
			out = append(out, g)
		}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
