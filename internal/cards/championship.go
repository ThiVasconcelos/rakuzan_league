package cards

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// The championship view and the Nota Rakuzan (docs/riot_data.md,
// Championship view and Nota Rakuzan): the season's championship games at
// the player's league position, averaged and shrunk toward the league's
// mean there; the Nota then places each scoreboard metric between the
// league's lowest at the position and excellence.

const (
	leagueMinGames = 3  // games behind a championship axis
	smallLeague    = 6  // a championship axis on fewer games is small
	priorLines     = 10 // the scale's typical value weighs as this many lines in the prior

	notaMinGames  = 3  // championship games at the league position for a Nota
	notaMinPeers  = 3  // players there with notaMinGames games, self included
	notaFinal     = 6  // games from which the Nota is no longer provisional
	notaLow       = 55 // the league's lowest at the position
	notaFloorLean = 45 // where the floor leans while few peers qualify
	notaFloorPull = 4  // how many peers that lean weighs as
)

var leagueRules = rules{
	minMetricGames: 1,
	minAxisGames:   leagueMinGames,
	smallBelow:     smallLeague,
	agg:            func(Metric) Agg { return AggMean },
}

// notaWeights are the Nota Rakuzan's axis weights per position; early
// game, precision and evasion weigh 0.
var notaWeights = map[league.Position]map[Axis]float64{
	"top":     {Fighting: 20, Damage: 25, Survival: 20, Farming: 15, Gold: 10, Vision: 10},
	"jungle":  {Fighting: 30, Damage: 15, Survival: 20, Farming: 10, Gold: 5, Vision: 20},
	"mid":     {Fighting: 20, Damage: 30, Survival: 20, Farming: 10, Gold: 10, Vision: 10},
	"bot":     {Fighting: 15, Damage: 30, Survival: 20, Farming: 20, Gold: 10, Vision: 5},
	"support": {Fighting: 30, Damage: 10, Survival: 25, Farming: 0, Gold: 0, Vision: 35},
}

// OverallStatus says whether the Nota Rakuzan shows.
type OverallStatus string

const (
	OverallNoGames     OverallStatus = "no_games"    // no championship game this season
	OverallFewGames    OverallStatus = "few_games"   // 1–2 at the league position
	OverallFewPeers    OverallStatus = "few_peers"   // fewer than 3 players with 3+ games there
	OverallProvisional OverallStatus = "provisional" // 3–5 games
	OverallOK          OverallStatus = "ok"          // 6+ games
)

// Overall is the Nota Rakuzan, from championship games only.
//
//	{"value": 71 | null, "status": "ok", "position": "mid" | null, "games": 4, "peers": 6}
//
// value is 55–99, set only when status is provisional or ok; position is
// the league position; games the championship games there; peers the
// players with 3+ games there, self included.
type Overall struct {
	Value    *int          `json:"value"`
	Status   OverallStatus `json:"status"`
	Position *string       `json:"position"`
	Games    int           `json:"games"`
	Peers    int           `json:"peers"`
}

// championship is the season's championship lines, scored.
type championship struct {
	b         *Benchmarks
	lines     map[int64][]Row               // every counting line, by player
	positions map[int64]league.Position     // league position, by player
	aggs      map[int64][]*aggregate        // at the league position, by player
	series    map[int64]*AxisSeries         // by player
	priors    map[league.Position][]float64 // μ per Metrics entry
}

// loadChampionship scores every counting championship line of the season.
// A line counts while its series has a played result (not a walkover) with
// at least that many games. seasonID 0 is no season.
func loadChampionship(ctx context.Context, db *sql.DB, b *Benchmarks, seasonID int64) (*championship, error) {
	c := &championship{b: b, lines: map[int64][]Row{}, positions: map[int64]league.Position{},
		aggs: map[int64][]*aggregate{}, series: map[int64]*AxisSeries{}, priors: map[league.Position][]float64{}}
	if err := c.load(ctx, db, seasonID); err != nil {
		return nil, err
	}
	roster, err := rosterPositions(ctx, db, seasonID)
	if err != nil {
		return nil, err
	}
	for id, rows := range c.lines {
		c.positions[id] = leaguePosition(rows, roster[id])
	}
	for _, l := range lanes {
		c.priors[l.position] = c.prior(l.position)
	}
	for id, rows := range c.lines {
		pos := c.positions[id]
		at := rowsAt(rows, pos)
		c.aggs[id] = c.aggregates(at, pos)
		c.series[id] = assemble(pos, len(at), c.aggs[id], leagueRules)
	}
	return c, nil
}

// leagueQuery loads the season's counting lines: the scoreboard columns,
// then an attached Riot game's card_games row when it is derived.
var leagueQuery = func() string {
	cols := []string{"sgp.player_id", "sgp.position", "g.duration", "sgp.kills", "sgp.deaths", "sgp.assists",
		"sgp.cs", "sgp.gold", "sgp.damage", "sgp.vision_score", "sgp.kill_participation", "sgp.damage_share",
		"cg.time_played"}
	for _, m := range Metrics {
		cols = append(cols, "cg."+m.Column)
	}
	return "SELECT " + strings.Join(cols, ", ") + `
		FROM series_game_players sgp
		JOIN series_games g ON g.id = sgp.game_id
		JOIN series se ON se.id = g.series_id
		JOIN stages st ON st.id = se.stage_id
		LEFT JOIN card_games cg ON cg.match_id = g.match_id AND cg.puuid = sgp.puuid AND cg.usable = 1
		WHERE st.season_id = ? AND se.score_a IS NOT NULL AND se.walkover = 0
		  AND g.number <= se.score_a + se.score_b`
}()

func (c *championship) load(ctx context.Context, db *sql.DB, seasonID int64) error {
	rows, err := db.QueryContext(ctx, leagueQuery, seasonID)
	if err != nil {
		return fmt.Errorf("load championship lines: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			playerID int64
			l        scoreboardLine
			played   sql.NullInt64
			riot     = make([]sql.NullFloat64, len(Metrics))
		)
		dest := []any{&playerID, &l.position, &l.duration, &l.kills, &l.deaths, &l.assists,
			&l.cs, &l.gold, &l.damage, &l.vision, &l.killParticipation, &l.damageShare, &played}
		for i := range riot {
			dest = append(dest, &riot[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		r := l.row()
		if played.Valid && played.Int64 > 0 { // a Riot game reads its card_games row
			r.Minutes, r.Values = float64(played.Int64)/60, riot
		}
		c.lines[playerID] = append(c.lines[playerID], r)
	}
	return rows.Err()
}

// scoreboardLine is one series_game_players row as typed: the scoreboard
// fills the S metrics only.
type scoreboardLine struct {
	position                                         league.Position
	duration                                         int // seconds
	kills, deaths, assists, cs, gold, damage, vision int
	killParticipation, damageShare                   sql.NullFloat64
}

// row returns the line's metric values, every non-scoreboard metric
// unknown; min is the game's duration.
func (l scoreboardLine) row() Row {
	minutes := float64(l.duration) / 60
	perMin := func(n int) sql.NullFloat64 { return sql.NullFloat64{Float64: float64(n) / minutes, Valid: true} }
	known := map[string]sql.NullFloat64{
		"kill_participation": l.killParticipation,
		"takedowns_per_min":  perMin(l.kills + l.assists),
		"damage_per_min":     perMin(l.damage),
		"damage_share":       l.damageShare,
		"deaths_per_min":     perMin(l.deaths),
		"cs_per_min":         perMin(l.cs),
		"gold_per_min":       perMin(l.gold),
		"vision_per_min":     perMin(l.vision),
	}
	r := Row{Position: l.position, Minutes: minutes, Values: make([]sql.NullFloat64, len(Metrics))}
	for i, m := range Metrics {
		r.Values[i] = known[m.Column]
	}
	return r
}

// rosterPositions returns each approved roster entry's position this
// season, by player.
func rosterPositions(ctx context.Context, db *sql.DB, seasonID int64) (map[int64]league.Position, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT r.player_id, COALESCE(r.position, '') FROM roster_entries r JOIN teams t ON t.id = r.team_id
		WHERE t.season_id = ? AND r.status = 'approved'`, seasonID)
	if err != nil {
		return nil, fmt.Errorf("load roster positions: %w", err)
	}
	defer rows.Close()
	out := map[int64]league.Position{}
	for rows.Next() {
		var (
			id  int64
			pos league.Position
		)
		if err := rows.Scan(&id, &pos); err != nil {
			return nil, err
		}
		out[id] = pos
	}
	return out, rows.Err()
}

// leaguePosition is the position with the most lines; a tie goes to the
// roster position, else to the earlier lane.
func leaguePosition(rows []Row, roster league.Position) league.Position {
	count := map[league.Position]int{}
	for _, r := range rows {
		count[r.Position]++
	}
	best := league.Position("")
	for _, l := range lanes {
		if count[l.position] > count[best] {
			best = l.position
		}
	}
	if laneIndex(roster) >= 0 && count[roster] == count[best] {
		return roster
	}
	return best
}

func rowsAt(rows []Row, p league.Position) []Row {
	var out []Row
	for _, r := range rows {
		if r.Position == p {
			out = append(out, r)
		}
	}
	return out
}

// leagueMean is metric i's championship mean over the rows' counting
// values (Metric.Counts): when pb is set, each value scaled to a game of
// typical length (a length curve) and winsorized, as scored; per-minute
// metrics as total over total minutes, the rest plain means. It returns
// the mean, the games that count and those where the metric is known.
func leagueMean(rows []Row, i int, pb *PositionBenchmark) (x float64, n, known int) {
	m := Metrics[i]
	var sum, weights float64
	for _, r := range rows {
		v := r.Values[i]
		if v.Valid {
			known++
		}
		if !m.Counts(v) {
			continue
		}
		n++
		value, w := v.Float64, 1.0
		if pb != nil {
			value = pb.winsorize(pb.Length.adjust(value, r.Minutes))
		}
		if m.Unit == UnitPerMin {
			w = r.Minutes
		}
		sum += value * w
		weights += w
	}
	if n == 0 || weights == 0 {
		return 0, n, known
	}
	return sum / weights, n, known
}

// prior is μ per metric at p: the mean of every line there this season,
// pulled toward the scale's typical value while lines are few, so a
// position with one or two players is never its own prior.
func (c *championship) prior(p league.Position) []float64 {
	var all []Row
	for _, rows := range c.lines {
		all = append(all, rowsAt(rows, p)...)
	}
	out := make([]float64, len(Metrics))
	for i, m := range Metrics {
		pb := c.b.position(m, p)
		if pb == nil {
			continue
		}
		l, n, _ := leagueMean(all, i, pb)
		out[i] = (float64(n)*l + priorLines*pb.Typical) / float64(n+priorLines)
	}
	return out
}

// aggregates scores one player's lines at their league position p.
func (c *championship) aggregates(rows []Row, p league.Position) []*aggregate {
	aggs := make([]*aggregate, len(Metrics))
	for i, m := range Metrics {
		pb := c.b.position(m, p)
		if pb == nil {
			continue
		}
		x, n, known := leagueMean(rows, i, pb)
		g := &aggregate{n: n, known: known}
		if n > 0 {
			g.real, _, _ = leagueMean(rows, i, nil) // as played: neither length-adjusted nor winsorized
			g.score = pb.score(shrink(x, c.priors[p][i], n, c.b.Metrics[m.Column].K, AggMean), m.LowerIsBetter)
		}
		aggs[i] = g
	}
	return aggs
}

// games is the number of the player's games at their league position.
func (c *championship) games(playerID int64) int {
	if s := c.series[playerID]; s != nil {
		return s.Games
	}
	return 0
}

// overall returns the player's Nota Rakuzan.
func (c *championship) overall(playerID int64) Overall {
	pos, ok := c.positions[playerID]
	if !ok {
		return Overall{Status: OverallNoGames}
	}
	var peers []int64
	for id, p := range c.positions {
		if p == pos && c.games(id) >= notaMinGames {
			peers = append(peers, id)
		}
	}
	o := Overall{Position: ptr(string(pos)), Games: c.games(playerID), Peers: len(peers)}
	switch {
	case o.Games < notaMinGames:
		o.Status = OverallFewGames
		return o
	case o.Peers < notaMinPeers:
		o.Status = OverallFewPeers
		return o
	case o.Games < notaFinal:
		o.Status = OverallProvisional
	default:
		o.Status = OverallOK
	}
	o.Value = c.nota(playerID, pos, peers)
	return o
}

// nota is round(Σ W[position][axis] · axis points / Σ W): an axis's points
// are the weighted mean of its scoreboard metrics' points, 55 at the floor
// F and 99 at excellence.
func (c *championship) nota(playerID int64, pos league.Position, peers []int64) *int {
	var total, weights float64
	for _, a := range Axes {
		w := notaWeights[pos][a]
		if w == 0 {
			continue
		}
		var sum, ws float64
		for i, m := range Metrics {
			g := c.aggs[playerID][i]
			if m.Axis != a || !m.Scoreboard || g == nil || g.n == 0 {
				continue
			}
			sum += m.Weight * notaPoints(roundScore(g.score), c.peerScores(peers, i))
			ws += m.Weight
		}
		if ws > 0 {
			total += w * sum / ws
			weights += w
		}
	}
	if weights == 0 {
		return nil
	}
	return ptr(int(math.Round(total / weights)))
}

// peerScores are the peers' scores on metric i, where they have one.
func (c *championship) peerScores(peers []int64, i int) []int {
	var out []int
	for _, id := range peers {
		if g := c.aggs[id][i]; g != nil && g.n > 0 {
			out = append(out, roundScore(g.score))
		}
	}
	return out
}

// notaPoints places a metric score s between the floor and excellence:
// F = (q·F_obs + 4·45) / (q + 4), F_obs the lowest of the q peers' scores,
// then 55 + 44 · clamp((s − F) / (99 − F), 0, 1).
func notaPoints(s int, peers []int) float64 {
	if len(peers) == 0 {
		return notaLow
	}
	lowest := peers[0]
	for _, p := range peers {
		lowest = min(lowest, p)
	}
	q := float64(len(peers))
	floor := (q*float64(lowest) + notaFloorPull*notaFloorLean) / (q + notaFloorPull)
	share := (float64(s) - floor) / (scoreExcellence - floor)
	return notaLow + (scoreExcellence-notaLow)*min(max(share, 0), 1)
}
