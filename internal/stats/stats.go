// Package stats computes the player card's details panel ("Mais
// detalhes") and the per-game rows of a player's game list, from stored
// match details, timelines and championship scoreboards. It derives and
// stores what a request reads (card_game_details, card_timelines), so a
// request never parses raw JSON. Spec: docs/riot_data.md (Card scoring v2:
// Details, Timelines, Per-game rows); JSON shapes: docs/players.md (API).
package stats

import (
	"math"
	"slices"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// agg is how a stat aggregates the view's games.
type agg int

const (
	aggTyp   agg = iota // the typical value: the median on ranked, the mean on league
	aggMean             // the mean: sparse counts whose median is 0 for most players
	aggRate             // the share of games with a 0/1 flag set
	aggTotal            // the sum over the games, with the per-game rate: rare events
	aggRatio            // a ratio of totals over the games
)

// Units of a stat's value (docs/players.md).
const (
	unitCount   = "count"
	unitPerMin  = "perMin"
	unitPercent = "percent" // 0-100; per-game values are fractions
	unitSeconds = "seconds"
	unitRatio   = "ratio"
)

// stat is one line of the details panel. Its per-game value comes, by key,
// from a card_games column when metric names a cards.Metrics entry (the
// radar inputs), from card_game_details (perGame), from the timeline
// (earlyTakedowns) or, for a ratio, from the per-game values of num and
// den.
type stat struct {
	key    string
	agg    agg
	unit   string
	metric string // cards.Metric.Key whose card_games column holds the value
	perMin bool   // a per-minute value: on league, total over total minutes
	noRef  bool   // no reference: casts and timeline values
	// aggRatio: Σ num / max(Σ den, denFloor) over the games where all are
	// known; with denFloor 0, unknown while Σ den is 0.
	num, den []string
	denFloor float64
}

// group is a section of the details panel, in the user's order.
type group struct {
	key   string
	stats []stat
}

// Ratio inputs: the K/D/A behind the KDA, the damage behind the shares.
var (
	takedowns = []string{"kills", "assists"}
	damageAll = []string{"damage"}
)

// groups is the details catalog (docs/riot_data.md, Details).
var groups = []group{
	{"combat", []stat{
		{key: "kills", unit: unitCount},
		{key: "deaths", unit: unitCount},
		{key: "assists", unit: unitCount},
		{key: "kda", agg: aggRatio, unit: unitRatio, num: takedowns, den: []string{"deaths"}, denFloor: 1},
		{key: "killParticipation", unit: unitPercent, metric: "killParticipation"},
		{key: "takedownsPerMin", unit: unitPerMin, metric: "takedownsPerMin", perMin: true},
		{key: "doubleKills", agg: aggTotal, unit: unitCount},
		{key: "tripleKills", agg: aggTotal, unit: unitCount},
		{key: "quadraKills", agg: aggTotal, unit: unitCount},
		{key: "pentaKills", agg: aggTotal, unit: unitCount},
		{key: "firstBlood", agg: aggRate, unit: unitPercent},
		{key: "soloKills", agg: aggMean, unit: unitCount},
		{key: "outnumberedKills", agg: aggMean, unit: unitCount},
		{key: "pickKillsWithAlly", unit: unitCount},
		{key: "immobilizeAndKill", unit: unitCount},
		{key: "killsNearEnemyTurret", agg: aggMean, unit: unitCount},
		{key: "killsUnderOwnTurret", agg: aggMean, unit: unitCount},
		{key: "aces", agg: aggTotal, unit: unitCount},
		{key: "perfectGames", agg: aggTotal, unit: unitCount},
		{key: "ccPerMin", unit: unitPerMin, perMin: true},
		{key: "immobilizationsPerMin", unit: unitPerMin, perMin: true},
		{key: keySkillshotsHit, unit: unitPerMin, metric: keySkillshotsHit, perMin: true},
		{key: keyEarlySkillshotsHit, unit: unitCount, metric: keyEarlySkillshotsHit},
		{key: "skillshotsDodgedPerMin", unit: unitPerMin, metric: "skillshotsDodgedPerMin", perMin: true},
		{key: "quickDodgesPerMin", agg: aggMean, unit: unitPerMin, metric: "quickDodgesPerMin", perMin: true},
		{key: "castsQ", unit: unitPerMin, perMin: true, noRef: true},
		{key: "castsW", unit: unitPerMin, perMin: true, noRef: true},
		{key: "castsE", unit: unitPerMin, perMin: true, noRef: true},
		{key: "castsR", unit: unitPerMin, perMin: true, noRef: true},
		{key: "summonerCasts", unit: unitCount, noRef: true},
	}},
	{"damage", []stat{
		{key: "damage", unit: unitCount},
		{key: "damagePerMin", unit: unitPerMin, metric: "damagePerMin", perMin: true},
		{key: "damageShare", unit: unitPercent, metric: "damageShare"},
		{key: "physicalShare", agg: aggRatio, unit: unitPercent, num: []string{keyPhysicalDamage}, den: damageAll},
		{key: "magicShare", agg: aggRatio, unit: unitPercent, num: []string{keyMagicDamage}, den: damageAll},
		{key: "trueShare", agg: aggRatio, unit: unitPercent, num: []string{keyTrueDamage}, den: damageAll},
		{key: "buildingDamagePerMin", unit: unitPerMin, perMin: true},
		{key: "epicMonsterDamagePerMin", unit: unitPerMin, perMin: true},
	}},
	{"survival", []stat{
		{key: "deathsPerMin", unit: unitPerMin, metric: "deathsPerMin", perMin: true},
		{key: "deadShare", unit: unitPercent, metric: "deadShare"},
		{key: "damageTakenPerMin", unit: unitPerMin, perMin: true},
		{key: "mitigatedPerMin", unit: unitPerMin, perMin: true},
		{key: "damageTakenShare", unit: unitPercent},
		{key: "healPerMin", unit: unitPerMin, perMin: true},
		{key: "timeDead", unit: unitSeconds},
		{key: "longestAlive", unit: unitSeconds},
		{key: "lowHpSurvivals", agg: aggTotal, unit: unitCount},
		{key: "ccSurvivals", agg: aggTotal, unit: unitCount},
		{key: "bigHitSurvivals", agg: aggTotal, unit: unitCount},
	}},
	{"team", []stat{
		{key: "allyHealPerMin", unit: unitPerMin, perMin: true},
		{key: "allyShieldPerMin", unit: unitPerMin, perMin: true},
		{key: "saves", agg: aggTotal, unit: unitCount},
		{key: "supportQuest", agg: aggRate, unit: unitPercent},
	}},
	{"farm", []stat{
		{key: "csPerMin", unit: unitPerMin, metric: "csPerMin", perMin: true},
		{key: "laneCsPerMin", unit: unitPerMin, perMin: true},
		{key: "jungleCsPerMin", unit: unitPerMin, perMin: true},
		{key: "gold", unit: unitCount},
		{key: "goldPerMin", unit: unitPerMin, metric: "goldPerMin", perMin: true},
		{key: "bountyGold", agg: aggMean, unit: unitCount},
		{key: "enemyJungleCs", unit: unitCount},
		{key: "buffsStolen", agg: aggTotal, unit: unitCount},
		{key: "scuttles", unit: unitCount},
	}},
	{"vision", []stat{
		{key: "visionScore", unit: unitCount},
		{key: "visionPerMin", unit: unitPerMin, metric: "visionPerMin", perMin: true},
		{key: "wardsPlacedPerMin", unit: unitPerMin, perMin: true},
		{key: "controlWardsPerMin", agg: aggMean, unit: unitPerMin, metric: "controlWardsPerMin", perMin: true},
		{key: "controlWardsBought", agg: aggMean, unit: unitCount},
		{key: "controlWardsPlaced", agg: aggMean, unit: unitCount},
		{key: "wardsKilledPerMin", unit: unitPerMin, metric: "wardsKilledPerMin", perMin: true},
		{key: "visionVsLaneOpponent", unit: unitPercent},
	}},
	{"objectives", []stat{
		{key: "turretTakedowns", unit: unitCount},
		{key: "plates", unit: unitCount},
		{key: "firstTower", agg: aggRate, unit: unitPercent},
		{key: "inhibitorTakedowns", agg: aggMean, unit: unitCount},
		{key: "nexusTakedowns", agg: aggTotal, unit: unitCount},
		{key: "dragonTakedowns", unit: unitCount},
		{key: "dragonSoul", agg: aggRate, unit: unitPercent},
		{key: "elders", agg: aggTotal, unit: unitCount},
		{key: "baronTakedowns", agg: aggMean, unit: unitCount},
		{key: "heraldTakedowns", agg: aggMean, unit: unitCount},
		{key: "voidgrubs", unit: unitCount},
		{key: "turretShare", agg: aggMean, unit: unitPercent},
		{key: "epicShare", agg: aggMean, unit: unitPercent},
		{key: "steals", agg: aggTotal, unit: unitCount},
	}},
	{"early", []stat{
		{key: "csAt10", unit: unitCount, metric: "csAt10"},
		{key: "maxCsLead", unit: unitCount, metric: "maxCsLead"},
		{key: "aheadAfterLaning", agg: aggRate, unit: unitPercent, metric: "laningLead"},
		{key: "maxLevelLead", unit: unitCount},
		{key: "aheadEarlyLaning", agg: aggRate, unit: unitPercent},
		{key: keyEarlyTakedowns, agg: aggMean, unit: unitCount, noRef: true},
		{key: "levelOneTakedowns", agg: aggTotal, unit: unitCount},
		{key: "gankKills", agg: aggMean, unit: unitCount},
		{key: "roamKills", agg: aggMean, unit: unitCount},
	}},
}

// keyEarlyTakedowns is the one stat a timeline gives per game.
const keyEarlyTakedowns = "earlyTakedowns"

// The skillshot hits: a game without one is no sample of either, the
// champion had no skillshot to land (scanGame).
const (
	keySkillshotsHit      = "skillshotsHitPerMin"
	keyEarlySkillshotsHit = "earlySkillshotsHit"
)

// statFor returns the catalog stat with key, or the one reading the radar
// metric key (laningLead is aheadAfterLaning); false without one.
func statFor(key string) (stat, bool) {
	for _, g := range groups {
		if i := slices.IndexFunc(g.stats, func(s stat) bool { return s.key == key || s.metric == key }); i >= 0 {
			return g.stats[i], true
		}
	}
	return stat{}, false
}

// metricOf returns the cards.Metrics entry of a radar-input stat.
func metricOf(s stat) (cards.Metric, bool) {
	i := slices.IndexFunc(cards.Metrics, func(m cards.Metric) bool { return m.Key == s.metric })
	if s.metric == "" || i < 0 {
		return cards.Metric{}, false
	}
	return cards.Metrics[i], true
}

// game is one game's per-game values, by stat key; unknown keys are absent.
type game struct {
	player      int64           // championship games: whose line it is
	position    league.Position // where it was played; empty when a ranked game gave none
	champion    cards.Champion  // who was played
	championKey int             // its championId, what the queries filter on
	win         bool
	start       string  // when it started, RFC 3339 UTC: orders the latest games
	minutes     float64 // time played
	values      map[string]float64
	timeline    *Timeline // nil without one
}

// aggregate is a stat over the games: value, the per-game rate of a total,
// and how many games knew it (0: none, and the stat is hidden). ranked
// picks the view's typical value: the median, else the mean.
func (s stat) aggregate(games []game, ranked bool) (value float64, perGame *float64, n int) {
	if s.agg == aggRatio {
		var num, den float64
		for _, g := range games {
			x, okNum := sumOf(g.values, s.num)
			y, okDen := sumOf(g.values, s.den)
			if okNum && okDen {
				num, den, n = num+x, den+y, n+1
			}
		}
		if n == 0 || max(den, s.denFloor) == 0 {
			return 0, nil, 0
		}
		return s.scale(num / max(den, s.denFloor)), nil, n
	}
	var xs []float64
	var weighted, minutes float64
	for _, g := range games {
		if x, ok := g.values[s.key]; ok {
			xs = append(xs, x)
			weighted += x * g.minutes
			minutes += g.minutes
		}
	}
	n = len(xs)
	switch {
	case n == 0:
		return 0, nil, 0
	case s.agg == aggTotal:
		total := sumFloats(xs)
		return total, ptr(round(total/float64(n), 3)), n
	case s.agg == aggTyp && ranked:
		value = median(xs)
	case s.perMin && !ranked && minutes > 0:
		value = weighted / minutes // Σ count / Σ minutes: a short game weighs less
	default:
		value = sumFloats(xs) / float64(n)
	}
	return s.scale(value), nil, n
}

// line is s over the games beside its reference from ref, as the panel
// shows it; false when no game knows it.
func (s stat) line(games []game, ranked bool, ref func(stat) *float64) (Stat, bool) {
	value, perGame, n := s.aggregate(games, ranked)
	if n == 0 {
		return Stat{}, false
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
	return st, true
}

// label is the agg the JSON names for a view.
func (s stat) label(ranked bool) string {
	switch s.agg {
	case aggTyp:
		if ranked {
			return "median"
		}
		return "mean"
	case aggMean:
		return "mean"
	case aggRate:
		return "rate"
	case aggTotal:
		return "total"
	}
	return "ratio"
}

// scale turns a per-game value into the stat's unit: fractions and 0/1
// flags into percent.
func (s stat) scale(x float64) float64 {
	if s.unit == unitPercent {
		return 100 * x
	}
	return x
}

// rounded rounds a value for the JSON: percentages to one decimal, other
// real values to two (docs/players.md, API).
func (s stat) rounded(x float64) float64 {
	if s.unit == unitPercent {
		return round(x, 1)
	}
	return round(x, 2)
}

// sumOf adds the values of keys; known when every key is.
func sumOf(values map[string]float64, keys []string) (float64, bool) {
	total := 0.0
	for _, k := range keys {
		v, ok := values[k]
		if !ok {
			return 0, false
		}
		total += v
	}
	return total, true
}

// References returns the reference value of every stat that has one and is
// not a radar input (whose reference is its benchmarks.json "metrics"
// entry), per position, from the per-game values of a reference population
// grouped by position: the detail stats (DetailStats), plus the card_games
// value of a stat that reads one, such as earlySkillshotsHit. It is the
// median for a typical value, the mean for mean, rate and total stats (a
// total's per-game rate), and the ratio of totals for ratios; a stat no row
// knows has none. Values are per-game units (fractions, not percent). The
// benchmarks generator writes them to benchmarks.json "details".
func References(byPosition map[league.Position][]map[string]float64) map[string]map[league.Position]float64 {
	out := map[string]map[league.Position]float64{}
	for _, g := range groups {
		for _, s := range g.stats {
			if m, ok := metricOf(s); s.noRef || ok && m.Axis != "" {
				continue
			}
			for position, rows := range byPosition {
				games := make([]game, len(rows))
				for i, values := range rows {
					games[i] = game{values: values}
				}
				ref := s
				ref.unit = unitCount // per-game units
				v, perGame, n := ref.aggregate(games, true)
				if n == 0 {
					continue
				}
				if perGame != nil {
					v = *perGame
				}
				if out[s.key] == nil {
					out[s.key] = map[league.Position]float64{}
				}
				out[s.key][position] = v
			}
		}
	}
	return out
}

func median(xs []float64) float64 {
	xs = slices.Clone(xs)
	slices.Sort(xs)
	n := len(xs)
	if n%2 == 1 {
		return xs[n/2]
	}
	return (xs[n/2-1] + xs[n/2]) / 2
}

func sumFloats(xs []float64) float64 {
	total := 0.0
	for _, x := range xs {
		total += x
	}
	return total
}

func round(x float64, places int) float64 {
	scale := math.Pow(10, float64(places))
	return math.Round(x*scale) / scale
}

func ptr[T any](v T) *T { return &v }
