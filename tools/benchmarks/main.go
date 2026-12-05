// Command benchmarks generates internal/cards/benchmarks.json, the axis
// scale of every scored metric and position, from a copy of the league
// database and the hand-set anchors (docs/riot_data.md, "Benchmarks file
// and generator"). It prints a report for the regeneration commit.
//
//	go run ./tools/benchmarks -db <copy> [-anchors tools/benchmarks/anchors.json]
//		[-out internal/cards/benchmarks.json] [-since 2026-01-01] [-version 2026.1]
//
// -db is a `server backup` (or VACUUM INTO) copy, opened read-only; never
// the live file. No environment variable is read.
package main

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
	"github.com/ThiVasconcelos/rakuzan_league/internal/stats"
)

const (
	minRowsPerPosition = 1000 // reference rows a position needs
	deadBand           = 0.03 // a generated knot moving less than this share of |excellence − typical| keeps its old value
	fairnessGames      = 3    // reference games an account needs at a position for the fairness check
	fairnessSpread     = 2.0  // positions whose top-10% ratios differ by more are flagged
	minRankedGames     = 15   // games a league player needs for their axes in the report
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "benchmarks:", err)
		os.Exit(1)
	}
}

func run(args []string, report io.Writer) error {
	flags := flag.NewFlagSet("benchmarks", flag.ContinueOnError)
	dbPath := flags.String("db", "", "a copy of the league database (server backup), opened read-only")
	anchorsPath := flags.String("anchors", "tools/benchmarks/anchors.json", "the hand-set anchors")
	outPath := flags.String("out", "internal/cards/benchmarks.json", "the benchmarks file to write")
	sinceFlag := flags.String("since", "2026-01-01", "the first day of the reference games")
	version := flags.String("version", "", "the file's version (default: the current file's)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" || flags.NArg() > 0 {
		return errors.New("usage: benchmarks -db <copy> [-anchors FILE] [-out FILE] [-since YYYY-MM-DD] [-version V]")
	}
	since, err := time.Parse(time.DateOnly, *sinceFlag)
	if err != nil {
		return fmt.Errorf("-since: %w", err)
	}
	anchors, err := readAnchors(*anchorsPath)
	if err != nil {
		return err
	}
	old := readOld(*outPath)
	if *version == "" {
		if old == nil {
			return errors.New("-version is required: no current file to take it from")
		}
		*version = old.Version
	}

	conn, err := sql.Open("sqlite", "file:"+*dbPath+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer conn.Close()
	pop, err := loadPopulation(conn, since)
	if err != nil {
		return err
	}
	b, rhos, err := generate(pop, anchors, old, *version)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*outPath, append(data, '\n'), 0o644); err != nil {
		return err
	}
	writeReport(report, pop, b, old, rhos)
	return nil
}

// anchorsFile is tools/benchmarks/anchors.json: per metric its kind, a
// source note and whether each game is scaled to a typical game length
// (lengthCurve); per position every knot for a standard metric — floor,
// typical and excellence, or knots alone up to 99 — the excellence only for
// a curated league-referenced one.
type anchorsFile struct {
	Metrics map[string]struct {
		Kind        cards.AxisKind                   `json:"kind"`
		Source      string                           `json:"source"`
		LengthCurve bool                             `json:"lengthCurve"`
		Positions   map[league.Position]*cards.Scale `json:"positions"`
	} `json:"metrics"`
}

func readAnchors(path string) (*anchorsFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var a anchorsFile
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, m := range cards.Metrics {
		if m.Axis == "" {
			continue
		}
		am, ok := a.Metrics[m.Column]
		if !ok || am.Kind != m.Axis.Kind() {
			return nil, fmt.Errorf("%s: %s needs kind %q (the Go rule)", path, m.Column, m.Axis.Kind())
		}
	}
	return &a, nil
}

// readOld returns the current benchmarks file, or nil without a usable one.
func readOld(path string) *cards.Benchmarks {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var b cards.Benchmarks
	if json.Unmarshal(data, &b) != nil || b.Version == "" {
		return nil
	}
	return &b
}

// population is the reference: the anonymous participants of the stored
// solo/duo games, league players excluded; the league players' own rows
// feed the report only.
type population struct {
	ref     cards.Reference
	rows    map[league.Position][]cards.Row
	details map[league.Position][]map[string]float64 // the rows' detail stats (stats.DetailStats)
	players []leaguePlayer
}

type leaguePlayer struct {
	nickname string
	roster   league.Position
	rows     []cards.Row
}

func loadPopulation(conn *sql.DB, since time.Time) (*population, error) {
	players, err := loadLeaguePlayers(conn)
	if err != nil {
		return nil, err
	}
	byPUUID := map[string]*leaguePlayer{}
	for puuid, p := range players {
		byPUUID[puuid] = p
	}
	rows, err := conn.Query(`
		SELECT game_start, data FROM riot_matches
		WHERE queue_id = ? AND remake = 0 AND game_start >= ?
		ORDER BY game_start`, riot.QueueRankedSolo, since.Format(time.RFC3339))
	if err != nil {
		return nil, fmt.Errorf("load matches: %w", err)
	}
	defer rows.Close()
	pop := &population{ref: cards.Reference{Queue: riot.QueueRankedSolo}, rows: map[league.Position][]cards.Row{},
		details: map[league.Position][]map[string]float64{}}
	var patchLow, patchHigh [2]int
	for rows.Next() {
		var (
			start string
			data  []byte
		)
		if err := rows.Scan(&start, &data); err != nil {
			return nil, err
		}
		detail, err := gunzip(data)
		if err != nil {
			continue
		}
		derived := cards.DeriveMatch(detail)
		if len(derived) == 0 {
			continue // a remake or an unfinished game
		}
		details, err := stats.DetailStats(detail, nil)
		if err != nil {
			continue
		}
		pop.ref.Games++
		day := start[:len(time.DateOnly)]
		if pop.ref.From == "" {
			pop.ref.From = day
		}
		pop.ref.To = day
		if p, ok := patch(detail); ok {
			if patchLow == [2]int{} || less(p, patchLow) {
				patchLow = p
			}
			if less(patchHigh, p) {
				patchHigh = p
			}
		}
		for _, r := range derived {
			if p, ok := byPUUID[r.PUUID]; ok {
				p.rows = append(p.rows, r)
				continue
			}
			if r.Position != "" {
				pop.rows[r.Position] = append(pop.rows[r.Position], r)
				pop.details[r.Position] = append(pop.details[r.Position], details[r.PUUID])
				pop.ref.PlayerGames++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	pop.ref.Patches = fmt.Sprintf("%d.%d-%d.%d", patchLow[0], patchLow[1], patchHigh[0], patchHigh[1])
	for _, p := range players {
		pop.players = append(pop.players, *p)
	}
	slices.SortFunc(pop.players, func(a, b leaguePlayer) int {
		return cmp.Compare(strings.ToLower(a.nickname), strings.ToLower(b.nickname))
	})
	return pop, nil
}

// loadLeaguePlayers returns every linked player by PUUID, with their
// position on the current season's roster.
func loadLeaguePlayers(conn *sql.DB) (map[string]*leaguePlayer, error) {
	rows, err := conn.Query(`
		SELECT p.puuid, p.nickname, COALESCE((
			SELECT r.position FROM roster_entries r JOIN teams t ON t.id = r.team_id
			WHERE r.player_id = p.id AND r.status = 'approved'
			  AND t.season_id = (SELECT MAX(id) FROM seasons)
			ORDER BY t.id LIMIT 1), '')
		FROM players p WHERE p.puuid IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("load league players: %w", err)
	}
	defer rows.Close()
	out := map[string]*leaguePlayer{}
	for rows.Next() {
		var (
			puuid string
			p     leaguePlayer
		)
		if err := rows.Scan(&puuid, &p.nickname, &p.roster); err != nil {
			return nil, err
		}
		out[puuid] = &p
	}
	return out, rows.Err()
}

func gunzip(data []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

// patch reads a detail's major.minor game version.
func patch(detail []byte) ([2]int, bool) {
	var m struct {
		Info struct {
			GameVersion string `json:"gameVersion"`
		} `json:"info"`
	}
	if json.Unmarshal(detail, &m) != nil {
		return [2]int{}, false
	}
	parts := strings.SplitN(m.Info.GameVersion, ".", 3)
	if len(parts) < 2 {
		return [2]int{}, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	return [2]int{major, minor}, err1 == nil && err2 == nil
}

func less(a, b [2]int) bool { return a[0] < b[0] || a[0] == b[0] && a[1] < b[1] }

// generate builds the file: per (metric, position) the reference
// distribution and the knots, per metric k.
func generate(pop *population, anchors *anchorsFile, old *cards.Benchmarks, version string) (*cards.Benchmarks, map[string]float64, error) {
	for _, l := range positions() {
		if n := len(pop.rows[l]); n < minRowsPerPosition {
			return nil, nil, fmt.Errorf("%d reference rows at %s, fewer than %d", n, l, minRowsPerPosition)
		}
	}
	b := &cards.Benchmarks{
		Version:     version,
		GeneratedAt: time.Now().Format(time.DateOnly),
		Reference:   pop.ref,
		Metrics:     map[string]*cards.MetricBenchmark{},
		Details:     stats.References(pop.details),
	}
	for _, byPosition := range b.Details {
		for p, v := range byPosition {
			byPosition[p] = sig4(v)
		}
	}
	rhos := map[string]float64{}
	typicalMinutes := medianMinutes(pop.rows)
	for i, m := range cards.Metrics {
		if m.Axis == "" {
			continue
		}
		mb := &cards.MetricBenchmark{Positions: map[league.Position]*cards.PositionBenchmark{}}
		var posRhos []float64
		for _, p := range positions() {
			values, byAccount := known(pop.rows[p], i)
			pb := distribution(values)
			mb.Positions[p] = pb
			if m.ScoredAt(p) {
				posRhos = append(posRhos, rho(byAccount, pb))
			}
		}
		rhos[m.Column] = median(posRhos)
		mb.K = shrinkK(rhos[m.Column])
		anchor := anchors.Metrics[m.Column]
		for _, p := range positions() {
			if !m.ScoredAt(p) {
				continue
			}
			pb := mb.Positions[p]
			if anchor.LengthCurve {
				pb.Length = lengthCurve(pop.rows[p], i, typicalMinutes)
			}
			fixed := anchor.Positions[p]
			if m.Axis.Kind() == cards.KindStandard {
				s, err := standardScale(fixed)
				if err != nil {
					return nil, nil, fmt.Errorf("anchors: %s %s: %w", m.Column, p, err)
				}
				pb.Scale = s
				continue
			}
			pb.Scale = leagueScale(m, pb, rhos[m.Column], fixed, oldScale(old, m.Column, p))
		}
		roundAll(mb)
		b.Metrics[m.Column] = mb
	}
	if err := b.Check(); err != nil {
		return nil, nil, fmt.Errorf("generated file: %w", err)
	}
	return b, rhos, nil
}

func positions() []league.Position {
	return []league.Position{"top", "jungle", "mid", "bot", "support"}
}

// known returns metric i's counting values in rows (Metric.Counts:
// precision's reference holds games with a hit only), and by account.
func known(rows []cards.Row, i int) ([]float64, map[string][]float64) {
	var values []float64
	byAccount := map[string][]float64{}
	for _, r := range rows {
		if v := r.Values[i]; cards.Metrics[i].Counts(v) {
			values = append(values, v.Float64)
			byAccount[r.PUUID] = append(byAccount[r.PUUID], v.Float64)
		}
	}
	return values, byAccount
}

// standardScale is a standard metric's hand-set scale: floor, typical and
// excellence as given, or knots alone (no excellence) read by
// cards.ScaleFromKnots.
func standardScale(fixed *cards.Scale) (*cards.Scale, error) {
	switch {
	case fixed == nil:
		return nil, errors.New("no knots")
	case fixed.Excellence == 0 && len(fixed.Knots) > 0:
		return cards.ScaleFromKnots(fixed.Knots)
	}
	return fixed, nil
}

// Length curve (docs/riot_data.md, Game length).
const (
	lengthBucket  = 5   // minutes per bucket
	minBucketRows = 100 // reference rows a bucket needs to be a point of the curve
)

// lengthCurve is metric i's expected value by game length over one
// position's rows: per 5-minute bucket of minutes with minBucketRows rows,
// the median at the bucket's midpoint; typical is the reference's median
// game length.
func lengthCurve(rows []cards.Row, i int, typical float64) *cards.LengthCurve {
	byBucket := map[int][]float64{}
	for _, r := range rows {
		if v := r.Values[i]; cards.Metrics[i].Counts(v) {
			bucket := int(r.Minutes / lengthBucket)
			byBucket[bucket] = append(byBucket[bucket], v.Float64)
		}
	}
	c := &cards.LengthCurve{TypicalMinutes: typical}
	for _, bucket := range slices.Sorted(maps.Keys(byBucket)) {
		if values := byBucket[bucket]; len(values) >= minBucketRows {
			c.Points = append(c.Points, [2]float64{(float64(bucket) + 0.5) * lengthBucket, median(values)})
		}
	}
	return c
}

// medianMinutes is the median game length over every position's rows.
func medianMinutes(byPosition map[league.Position][]cards.Row) float64 {
	var minutes []float64
	for _, rows := range byPosition {
		for _, r := range rows {
			minutes = append(minutes, r.Minutes)
		}
	}
	return median(minutes)
}

// distribution summarizes values: n, quantiles (linear interpolation), mean
// and the SD of the values winsorized to [p01, p99].
func distribution(values []float64) *cards.PositionBenchmark {
	s := slices.Sorted(slices.Values(values))
	pb := &cards.PositionBenchmark{N: len(s)}
	if len(s) == 0 {
		return pb
	}
	pb.P01, pb.P10, pb.P50 = quantile(s, .01), quantile(s, .10), quantile(s, .50)
	pb.P90, pb.P99 = quantile(s, .90), quantile(s, .99)
	pb.Mean = mean(s)
	w := make([]float64, len(s))
	for i, v := range s {
		w[i] = min(max(v, pb.P01), pb.P99)
	}
	pb.SD = sd(w)
	return pb
}

func quantile(sorted []float64, q float64) float64 {
	h := q * float64(len(sorted)-1)
	lo := int(math.Floor(h))
	if lo+1 >= len(sorted) {
		return sorted[len(sorted)-1]
	}
	return sorted[lo] + (h-float64(lo))*(sorted[lo+1]-sorted[lo])
}

func mean(xs []float64) float64 {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

func sd(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	m, ss := mean(xs), 0.0
	for _, x := range xs {
		ss += (x - m) * (x - m)
	}
	return math.Sqrt(ss / float64(len(xs)-1))
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(xs))
	if n := len(s); n%2 == 0 {
		return (s[n/2-1] + s[n/2]) / 2
	}
	return s[len(s)/2]
}

// rho is the between-player share of the per-game SD: a one-way random
// effects ANOVA over the accounts with 2+ games, on winsorized values.
func rho(byAccount map[string][]float64, pb *cards.PositionBenchmark) float64 {
	var groups [][]float64
	total := 0
	for _, values := range byAccount {
		if len(values) < 2 {
			continue
		}
		g := make([]float64, len(values))
		for i, v := range values {
			g[i] = min(max(v, pb.P01), pb.P99)
		}
		groups = append(groups, g)
		total += len(g)
	}
	if len(groups) < 2 {
		return 0
	}
	var all []float64
	ssw, dfw, sumSquares := 0.0, 0, 0.0
	for _, g := range groups {
		m := mean(g)
		for _, v := range g {
			ssw += (v - m) * (v - m)
		}
		dfw += len(g) - 1
		all = append(all, g...)
		sumSquares += float64(len(g) * len(g))
	}
	grand, ssb := mean(all), 0.0
	for _, g := range groups {
		d := mean(g) - grand
		ssb += float64(len(g)) * d * d
	}
	within := ssw / float64(dfw)
	msb := ssb / float64(len(groups)-1)
	n0 := (float64(total) - sumSquares/float64(total)) / float64(len(groups)-1)
	between := max(0, (msb-within)/n0)
	if between+within == 0 {
		return 0
	}
	return math.Sqrt(between / (between + within))
}

// shrinkK is (1 − ρ²) / ρ², clamped to [2, 8].
func shrinkK(rho float64) float64 {
	if rho <= 0 {
		return 8
	}
	return min(max((1-rho*rho)/(rho*rho), 2), 8)
}

// leagueScale is a league-referenced metric's scale at a position: floor
// p10 (p90 for lower is better), typical p50 (the mean for a
// mean-aggregated metric), excellence from the anchors or derived as
// typical + max(2·ρ·sd, 0.3·(p90 − p10)). A generated knot that moved less
// than the dead band keeps its old value.
func leagueScale(m cards.Metric, pb *cards.PositionBenchmark, rho float64, fixed, old *cards.Scale) *cards.Scale {
	sign := 1.0
	s := &cards.Scale{Floor: pb.P10, Typical: pb.P50}
	if m.LowerIsBetter {
		sign, s.Floor = -1, pb.P90
	}
	if m.Agg == cards.AggMean {
		s.Typical = pb.Mean
	}
	derived := fixed == nil || fixed.Excellence == 0
	if derived {
		s.Excellence = s.Typical + sign*max(2*rho*pb.SD, 0.3*math.Abs(pb.P90-pb.P10))
	} else {
		s.Excellence = fixed.Excellence
	}
	if old != nil {
		band := deadBand * math.Abs(old.Excellence-old.Typical)
		keep := func(v *float64, was float64) {
			if math.Abs(*v-was) < band {
				*v = was
			}
		}
		keep(&s.Floor, old.Floor)
		keep(&s.Typical, old.Typical)
		if derived {
			keep(&s.Excellence, old.Excellence)
		}
	}
	return s
}

func oldScale(old *cards.Benchmarks, column string, p league.Position) *cards.Scale {
	if old == nil || old.Metrics[column] == nil || old.Metrics[column].Positions[p] == nil {
		return nil
	}
	return old.Metrics[column].Positions[p].Scale
}

// roundAll rounds every value to 4 significant digits, so the diff reads.
func roundAll(mb *cards.MetricBenchmark) {
	mb.K = sig4(mb.K)
	for _, pb := range mb.Positions {
		for _, v := range []*float64{&pb.P01, &pb.P10, &pb.P50, &pb.Mean, &pb.P90, &pb.P99, &pb.SD} {
			*v = sig4(*v)
		}
		if pb.Scale != nil {
			s := *pb.Scale // anchors' scales are shared: round a copy
			s.Floor, s.Typical, s.Excellence = sig4(s.Floor), sig4(s.Typical), sig4(s.Excellence)
			pb.Scale = &s
		}
		if c := pb.Length; c != nil {
			c.TypicalMinutes = sig4(c.TypicalMinutes)
			for i := range c.Points {
				c.Points[i][1] = sig4(c.Points[i][1])
			}
		}
	}
}

func sig4(x float64) float64 {
	if x == 0 || math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	scale := math.Pow(10, 3-math.Floor(math.Log10(math.Abs(x))))
	v, _ := strconv.ParseFloat(strconv.FormatFloat(math.Round(x*scale)/scale, 'g', 4, 64), 64)
	return v
}

// writeReport prints what a regeneration commit carries: the anchor diff,
// each league player's ranked axes with the old and the new file, and the
// fairness check.
func writeReport(w io.Writer, pop *population, b, old *cards.Benchmarks, rhos map[string]float64) {
	fmt.Fprintf(w, "benchmarks %s: %d games, %d player-games, %s to %s, patches %s\n",
		b.Version, b.Reference.Games, b.Reference.PlayerGames, b.Reference.From, b.Reference.To, b.Reference.Patches)
	for _, p := range positions() {
		fmt.Fprintf(w, "  %s %d", p, len(pop.rows[p]))
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "\nANCHORS (old → new; floor 30, typical 60, excellence 99)")
	for _, m := range cards.Metrics {
		mb := b.Metrics[m.Column]
		if mb == nil {
			continue
		}
		oldK := "-"
		if old != nil && old.Metrics[m.Column] != nil {
			oldK = fmt.Sprint(old.Metrics[m.Column].K)
		}
		fmt.Fprintf(w, "%s (%s, rho %.2f, k %s → %v)\n", m.Column, m.Axis.Kind(), rhos[m.Column], oldK, mb.K)
		for _, p := range positions() {
			s := mb.Positions[p].Scale
			if s == nil {
				continue
			}
			was := oldScale(old, m.Column, p)
			fmt.Fprintf(w, "  %-8s floor %s  typical %s  excellence %s\n", p,
				change(was, s, func(s *cards.Scale) float64 { return s.Floor }),
				change(was, s, func(s *cards.Scale) float64 { return s.Typical }),
				change(was, s, func(s *cards.Scale) float64 { return s.Excellence }))
			if c := mb.Positions[p].Length; c != nil {
				fmt.Fprintf(w, "  %-8s by game length (typical %v min): %v\n", "", c.TypicalMinutes, c.Points)
			}
		}
	}

	fmt.Fprintln(w, "\nLEAGUE PLAYERS' RANKED AXES (solo/duo games; old → new)")
	for _, p := range pop.players {
		if len(p.rows) < minRankedGames {
			continue
		}
		pos := p.roster
		if !slices.Contains(positions(), pos) {
			pos = mostPlayed(p.rows)
		}
		now := cards.RankedAxes(b, p.rows, pos)
		var before *cards.AxisSeries
		if old != nil {
			before = cards.RankedAxes(old, p.rows, pos)
		}
		fmt.Fprintf(w, "%s (%s, %d games):", p.nickname, deref(now.Position), now.Games)
		for _, a := range cards.Axes {
			fmt.Fprintf(w, " %s %s", a, axisChange(before, now, a))
		}
		fmt.Fprintln(w)
	}

	fmt.Fprintln(w, "\nFAIRNESS (the reference's top-10% player per position: (top − typical) / (excellence − typical))")
	for i, m := range cards.Metrics {
		mb := b.Metrics[m.Column]
		if mb == nil {
			continue
		}
		var ratios []float64
		line := ""
		for _, p := range positions() {
			s := mb.Positions[p].Scale
			if s == nil {
				continue
			}
			r := topRatio(pop.rows[p], i, m.LowerIsBetter, mb.Positions[p])
			ratios = append(ratios, r)
			line += fmt.Sprintf("  %s %.2f", p, r)
		}
		flag := ""
		if lo, hi := slices.Min(ratios), slices.Max(ratios); lo <= 0 || hi/lo > fairnessSpread {
			flag = "  FLAG: positions differ more than 2×"
		}
		fmt.Fprintf(w, "%s:%s%s\n", m.Column, line, flag)
	}
}

func change(old, now *cards.Scale, get func(*cards.Scale) float64) string {
	if old == nil || get(old) == get(now) {
		return fmt.Sprint(get(now))
	}
	return fmt.Sprintf("%v → %v", get(old), get(now))
}

func axisChange(before, now *cards.AxisSeries, a cards.Axis) string {
	show := func(s *cards.AxisSeries) string {
		if s == nil || s.Values[a] == nil {
			return "–"
		}
		return strconv.Itoa(s.Values[a].Score)
	}
	if before == nil || show(before) == show(now) {
		return show(now)
	}
	return show(before) + "→" + show(now)
}

// mostPlayed is the lane with the most rows, the earlier one on a tie.
func mostPlayed(rows []cards.Row) league.Position {
	count := map[league.Position]int{}
	for _, r := range rows {
		count[r.Position]++
	}
	best := league.Position("")
	for _, p := range positions() {
		if count[p] > count[best] {
			best = p
		}
	}
	return best
}

// topRatio places the reference's top-10% account at a position (accounts
// with fairnessGames games, by their winsorized mean) on the scale: 0 at
// typical, 1 at excellence.
func topRatio(rows []cards.Row, i int, lowerIsBetter bool, pb *cards.PositionBenchmark) float64 {
	_, byAccount := known(rows, i)
	var means []float64
	for _, values := range byAccount {
		if len(values) < fairnessGames {
			continue
		}
		w := make([]float64, len(values))
		for j, v := range values {
			w[j] = min(max(v, pb.P01), pb.P99)
		}
		means = append(means, mean(w))
	}
	if len(means) == 0 || pb.Excellence == pb.Typical {
		return 0
	}
	slices.Sort(means)
	top := quantile(means, .9)
	if lowerIsBetter {
		top = quantile(means, .1)
	}
	return (top - pb.Typical) / (pb.Excellence - pb.Typical)
}

func deref(s *string) string {
	if s == nil {
		return "-"
	}
	return *s
}
