package stats

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
	View      View          `json:"view"`
	Status    string        `json:"status"`
	Queue     *string       `json:"queue"` // ranked only
	Position  *string       `json:"position"`
	Games     int           `json:"games"`
	Benchmark string        `json:"benchmark"`
	Groups    []Group       `json:"groups"`
	Timeline  *TimelineView `json:"timeline"`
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

// BuildDetails returns a player's details panel in view. Like the card, it
// first derives the player's games not derived yet, for at most
// detailsSyncTime.
func BuildDetails(ctx context.Context, db *sql.DB, playerID int64, view View) (Details, error) {
	card, err := cards.Build(ctx, db, playerID)
	if err != nil {
		return Details{}, err
	}
	d := Details{View: view, Status: StatusOK, Benchmark: card.Axes.Benchmark, Groups: []Group{}}
	puuid, err := playerPUUID(ctx, db, playerID)
	if err != nil {
		return Details{}, err
	}
	if puuid != "" {
		if _, err := Sync(ctx, db, []string{puuid}, time.Now().Add(detailsSyncTime)); err != nil {
			return Details{}, err
		}
	}
	var (
		games     []game
		refs      func(stat) *float64
		timelines []Timeline
	)
	switch view {
	case Ranked:
		if puuid == "" {
			d.Status = StatusNoRiotAccount
			return d, nil
		}
		if card.Axes.Ranked == nil || card.Queue == nil {
			d.Status = StatusNoGames
			return d, nil
		}
		d.Queue = card.Queue
		queueID := riot.QueueRankedSolo
		if *card.Queue == "flex" {
			queueID = riot.QueueRankedFlex
		}
		all, err := rankedGames(ctx, db, puuid, queueID)
		if err != nil {
			return Details{}, err
		}
		var position league.Position
		position, games = rankedAxesGames(all, league.Position(deref(card.Player.Position)))
		if position != "" {
			d.Position = ptr(string(position))
		}
		refs = rankedReference(cards.Bench(), position)
		if timelines, err = rankedTimelines(ctx, db, puuid); err != nil {
			return Details{}, err
		}
	case League:
		position := league.Position(deref(card.Overall.Position))
		if position == "" {
			d.Status = StatusNoGames
			return d, nil
		}
		d.Position = card.Overall.Position
		seasonID, err := league.CurrentSeasonID(ctx, db)
		if err != nil {
			return Details{}, err
		}
		everyone, err := leagueGames(ctx, db, seasonID, position)
		if err != nil {
			return Details{}, err
		}
		players := map[int64]bool{}
		for _, g := range everyone {
			players[g.player] = true
			if g.player == playerID {
				games = append(games, g.game)
				if g.timeline != nil {
					timelines = append(timelines, *g.timeline)
				}
			}
		}
		refs = leagueReference(everyone, len(players))
	}
	d.Games = len(games)
	if d.Games == 0 {
		d.Status = StatusNoGames
		return d, nil
	}
	d.Groups = buildGroups(games, view == Ranked, refs)
	d.Timeline = summarize(timelines)
	return d, nil
}

// buildGroups aggregates every stat over the games, in catalog order; a
// stat no game knows, and a group with no stat, are left out.
func buildGroups(games []game, ranked bool, ref func(stat) *float64) []Group {
	out := []Group{}
	for _, g := range groups {
		var stats []Stat
		for _, s := range g.stats {
			value, perGame, n := s.aggregate(games, ranked)
			if n == 0 {
				continue
			}
			st := Stat{Key: s.key, Agg: s.label(ranked), Unit: s.unit, Value: s.rounded(value), PerGame: perGame, Games: n}
			if !s.noRef {
				if r := ref(s); r != nil {
					st.Reference = ptr(roundRef(s, *r))
				}
			}
			if m, ok := metricOf(s); ok && m.Axis != "" {
				st.Axis = ptr(string(m.Axis))
			}
			stats = append(stats, st)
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
func leagueReference(everyone []leagueGame, players int) func(stat) *float64 {
	if players < minReferencePlayers {
		return func(stat) *float64 { return nil }
	}
	all := make([]game, len(everyone))
	for i, g := range everyone {
		all[i] = g.game
	}
	return func(s stat) *float64 {
		v, perGame, n := s.aggregate(all, false)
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

// metricColumns are the card_games columns of the stats that read one, in
// catalog order, with their stat keys.
var metricColumns = func() (out []struct{ key, column string }) {
	for _, g := range groups {
		for _, s := range g.stats {
			if m, ok := metricOf(s); ok {
				out = append(out, struct{ key, column string }{s.key, m.Column})
			}
		}
	}
	return out
}()

// gameColumns selects a Riot game's per-game values from card_games cg,
// card_game_details d and card_timelines t: minutes, the metric columns,
// the details JSON and the timeline JSON.
var gameColumns = func() string {
	cols := []string{"COALESCE(cg.time_played, 0) / 60.0"}
	for _, c := range metricColumns {
		cols = append(cols, "cg."+c.column)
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
// a game and its timeline (nil without one).
func scanGame(rows *sql.Rows, head ...any) (game, *Timeline, error) {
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
		return game{}, nil, err
	}
	values, t, err := decodeGame(details, tl)
	if err != nil {
		return game{}, nil, err
	}
	for i, c := range metricColumns {
		if metrics[i].Valid {
			values[c.key] = metrics[i].Float64
		}
	}
	if t != nil {
		values[keyEarlyTakedowns] = float64(t.EarlyTakedowns)
	}
	g.values = values
	return g, t, nil
}

// rankedGames returns an account's usable games in a ranked queue, with
// their positions.
func rankedGames(ctx context.Context, db *sql.DB, puuid string, queueID int) ([]game, error) {
	rows, err := db.QueryContext(ctx, `SELECT COALESCE(cg.position, ''), `+gameColumns+` FROM card_games cg`+gameJoins+`
		WHERE cg.puuid = ? AND cg.usable = 1 AND cg.queue_id = ?`, puuid, queueID)
	if err != nil {
		return nil, fmt.Errorf("load ranked games: %w", err)
	}
	defer rows.Close()
	var out []game
	for rows.Next() {
		var position league.Position
		g, _, err := scanGame(rows, &position)
		if err != nil {
			return nil, err
		}
		g.position = position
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
	var at []game
	for _, g := range all {
		if g.position == position {
			at = append(at, g)
		}
	}
	return position, at
}

// rankedTimelines returns the timelines of an account's latest usable
// ranked games (solo and flex) that have one, newest first.
func rankedTimelines(ctx context.Context, db *sql.DB, puuid string) ([]Timeline, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT t.data FROM card_games cg
		JOIN riot_matches rm ON rm.match_id = cg.match_id
		JOIN card_timelines t ON t.puuid = cg.puuid AND t.match_id = cg.match_id AND t.version = ?
		WHERE cg.puuid = ? AND cg.usable = 1 AND cg.queue_id IN (?, ?) AND t.data IS NOT NULL
		ORDER BY rm.game_start DESC, cg.match_id DESC
		LIMIT ?`, timelineVersion, puuid, riot.QueueRankedSolo, riot.QueueRankedFlex, latestTimelines)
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

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
