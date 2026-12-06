package cards

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Axis is a radar attribute of the player card.
type Axis string

const (
	Fighting  Axis = "fighting"
	Damage    Axis = "damage"
	Survival  Axis = "survival"
	Farming   Axis = "farming"
	Gold      Axis = "gold"
	Vision    Axis = "vision"
	EarlyGame Axis = "earlyGame"
	Precision Axis = "precision"
	Evasion   Axis = "evasion"
)

// Axes in radar order.
var Axes = []Axis{Fighting, Damage, Survival, Farming, Gold, Vision, EarlyGame, Precision, Evasion}

// AxisKind is where an axis takes its low end from (docs/riot_data.md,
// The axis scale): standard axes have every knot fixed by hand;
// league-referenced ones take floor and typical from the reference
// population.
type AxisKind string

const (
	KindStandard AxisKind = "standard"
	KindLeague   AxisKind = "league"
)

// Kind is the axis's kind: Damage, Survival, Farming, Gold and Vision are
// standard, the rest league-referenced.
func (a Axis) Kind() AxisKind {
	switch a {
	case Damage, Survival, Farming, Gold, Vision:
		return KindStandard
	}
	return KindLeague
}

// Unit is how a metric's value reads: per minute, a percentage (shares, and
// the share of games ahead after laning) or a count per game.
type Unit string

const (
	UnitPerMin  Unit = "perMin"
	UnitPercent Unit = "percent"
	UnitCount   Unit = "count"
)

// Agg is how a view aggregates a metric over games: the ranked view takes
// the median, or the mean where the per-game median is 0 for most players;
// the championship view always takes the mean.
type Agg string

const (
	AggMedian Agg = "median"
	AggMean   Agg = "mean"
)

// Metric is one per-game input, stored in a card_games column. value
// reports false when the game does not tell (a missing challenges key).
type Metric struct {
	Column        string // card_games column and benchmarks.json key
	Key           string // the card's JSON key
	Axis          Axis   // empty: stored for the details panel, never scored
	LowerIsBetter bool
	Unit          Unit
	Agg           Agg     // in the ranked view
	Weight        float64 // inside its axis
	Scoreboard    bool    // on the scoreboard an admin types (S): the Nota Rakuzan's inputs
	NotSupport    bool    // not scored at support
	value         func(p participant) (float64, bool)
}

// Metrics are the per-game inputs, each axis's headline first. Formulas
// and weights: docs/riot_data.md, "Card scoring v2" (Axes and metrics).
var Metrics = []Metric{
	{"kill_participation", "killParticipation", Fighting, false, UnitPercent, AggMedian, 2, true, false,
		func(p participant) (float64, bool) { return p.Challenges.KillParticipation.get() }},
	{"takedowns_per_min", "takedownsPerMin", Fighting, false, UnitPerMin, AggMedian, 1, true, false,
		func(p participant) (float64, bool) { return p.perMin(float64(p.Kills + p.Assists)), true }},
	{"damage_per_min", "damagePerMin", Damage, false, UnitPerMin, AggMedian, 1, true, false,
		func(p participant) (float64, bool) { return p.perMin(float64(p.TotalDamageDealtToChampions)), true }},
	{"damage_share", "damageShare", Damage, false, UnitPercent, AggMedian, 2, true, false,
		func(p participant) (float64, bool) { return p.Challenges.TeamDamagePercentage.get() }},
	{"deaths_per_min", "deathsPerMin", Survival, true, UnitPerMin, AggMedian, 1, true, false,
		func(p participant) (float64, bool) { return p.perMin(float64(p.Deaths)), true }},
	{"dead_share", "deadShare", Survival, true, UnitPercent, AggMedian, 1, false, false,
		func(p participant) (float64, bool) {
			return float64(p.TotalTimeSpentDead) / float64(p.TimePlayed), true
		}},
	// Scored at support too, on the mid/top knots (the user, 2026-12-05):
	// low by the role's nature, and shown anyway.
	{"cs_per_min", "csPerMin", Farming, false, UnitPerMin, AggMedian, 1, true, false,
		func(p participant) (float64, bool) { return p.perMin(float64(p.cs())), true }},
	{"gold_per_min", "goldPerMin", Gold, false, UnitPerMin, AggMedian, 1, true, false,
		func(p participant) (float64, bool) { return p.perMin(float64(p.GoldEarned)), true }},
	{"vision_per_min", "visionPerMin", Vision, false, UnitPerMin, AggMedian, 2, true, false,
		func(p participant) (float64, bool) { return p.perMin(float64(p.VisionScore)), true }},
	{"control_wards_per_min", "controlWardsPerMin", Vision, false, UnitPerMin, AggMean, 1, false, false,
		func(p participant) (float64, bool) { return p.perMin(float64(p.DetectorWardsPlaced)), true }},
	{"wards_killed_per_min", "wardsKilledPerMin", Vision, false, UnitPerMin, AggMedian, 1, false, false,
		func(p participant) (float64, bool) { return p.perMin(float64(p.WardsKilled)), true }},
	{"cs_at_10", "csAt10", EarlyGame, false, UnitCount, AggMedian, 1, false, true,
		func(p participant) (float64, bool) {
			laneCS, okLane := p.Challenges.LaneMinionsFirst10Minutes.get()
			jungleCS, okJungle := p.Challenges.JungleCsBefore10Minutes.get()
			return laneCS + jungleCS, okLane && okJungle
		}},
	{"max_cs_lead", "maxCsLead", EarlyGame, false, UnitCount, AggMedian, 1, false, false,
		func(p participant) (float64, bool) { return p.Challenges.MaxCsAdvantageOnLaneOpponent.get() }},
	{"laning_lead", "laningLead", EarlyGame, false, UnitPercent, AggMean, 1, false, false,
		func(p participant) (float64, bool) { return p.Challenges.LaningPhaseGoldExpAdvantage.get() }},
	{"skillshots_hit_per_min", "skillshotsHitPerMin", Precision, false, UnitPerMin, AggMedian, 1, false, false,
		func(p participant) (float64, bool) { return p.challengePerMin(p.Challenges.SkillshotsHit) }},
	// A count shown in the details panel only: precision scores hits per
	// minute alone.
	{"early_skillshots_hit", "earlySkillshotsHit", "", false, UnitCount, AggMedian, 0, false, false,
		func(p participant) (float64, bool) { return p.Challenges.LandSkillShotsEarlyGame.get() }},
	{"skillshots_dodged_per_min", "skillshotsDodgedPerMin", Evasion, false, UnitPerMin, AggMedian, 1, false, false,
		func(p participant) (float64, bool) { return p.challengePerMin(p.Challenges.SkillshotsDodged) }},
	{"quick_dodges_per_min", "quickDodgesPerMin", Evasion, false, UnitPerMin, AggMean, 1, false, false,
		func(p participant) (float64, bool) { return p.challengePerMin(p.Challenges.DodgeSkillShotsSmallWindow) }},
}

// ScoredAt reports whether the metric scores an axis at position p.
func (m Metric) ScoredAt(p league.Position) bool {
	return m.Axis != "" && laneIndex(p) >= 0 && !(m.NotSupport && p == "support")
}

// Counts reports whether a game's value enters the metric: it is known
// and, for precision, above 0 — a game without a skillshot hit is left out,
// the champion had none to land (docs/league_rules.md, Player cards).
func (m Metric) Counts(v sql.NullFloat64) bool {
	return v.Valid && (m.Axis != Precision || v.Float64 > 0)
}

// matchDetail is the part of a match-v5 detail the cards read. Behavior
// flags (wasAfk and the like) are deliberately absent: never read them.
type matchDetail struct {
	Info struct {
		EndOfGameResult string        `json:"endOfGameResult"`
		Participants    []participant `json:"participants"`
	} `json:"info"`
}

type participant struct {
	PUUID                       string     `json:"puuid"`
	TeamPosition                string     `json:"teamPosition"`
	ChampionID                  int        `json:"championId"`
	ChampionName                string     `json:"championName"`
	Win                         bool       `json:"win"`
	TimePlayed                  int        `json:"timePlayed"` // seconds
	Kills                       int        `json:"kills"`
	Deaths                      int        `json:"deaths"`
	Assists                     int        `json:"assists"`
	PentaKills                  int        `json:"pentaKills"`
	TotalDamageDealtToChampions int        `json:"totalDamageDealtToChampions"`
	TotalTimeSpentDead          int        `json:"totalTimeSpentDead"` // seconds
	TotalMinionsKilled          int        `json:"totalMinionsKilled"`
	NeutralMinionsKilled        int        `json:"neutralMinionsKilled"`
	GoldEarned                  int        `json:"goldEarned"`
	VisionScore                 int        `json:"visionScore"`
	DetectorWardsPlaced         int        `json:"detectorWardsPlaced"`
	WardsKilled                 int        `json:"wardsKilled"`
	GameEndedInEarlySurrender   bool       `json:"gameEndedInEarlySurrender"`
	TeamEarlySurrendered        bool       `json:"teamEarlySurrendered"`
	Challenges                  challenges `json:"challenges"`
}

// challenges come and go between patches: each one is known only when
// present.
type challenges struct {
	KillParticipation            number `json:"killParticipation"`
	TeamDamagePercentage         number `json:"teamDamagePercentage"`
	LaneMinionsFirst10Minutes    number `json:"laneMinionsFirst10Minutes"`
	JungleCsBefore10Minutes      number `json:"jungleCsBefore10Minutes"`
	MaxCsAdvantageOnLaneOpponent number `json:"maxCsAdvantageOnLaneOpponent"`
	LaningPhaseGoldExpAdvantage  number `json:"laningPhaseGoldExpAdvantage"`
	SkillshotsHit                number `json:"skillshotsHit"`
	LandSkillShotsEarlyGame      number `json:"landSkillShotsEarlyGame"`
	SkillshotsDodged             number `json:"skillshotsDodged"`
	DodgeSkillShotsSmallWindow   number `json:"dodgeSkillShotsSmallWindow"`
}

// number is a JSON number that may be missing: a missing, null or
// non-numeric value is unknown, not zero.
type number struct {
	v     float64
	known bool
}

func (n *number) UnmarshalJSON(b []byte) error {
	v, err := strconv.ParseFloat(string(b), 64)
	*n = number{v: v, known: err == nil}
	return nil
}

func (n number) get() (float64, bool) { return n.v, n.known }

func (p participant) cs() int { return p.TotalMinionsKilled + p.NeutralMinionsKilled }

// perMin divides x by the participant's minutes played; usable games have
// a positive timePlayed.
func (p participant) perMin(x float64) float64 { return x * 60 / float64(p.TimePlayed) }

func (p participant) challengePerMin(n number) (float64, bool) {
	v, ok := n.get()
	return p.perMin(v), ok
}

// values are the participant's per-game metric values, by Metrics entry.
func (p participant) values() []sql.NullFloat64 {
	out := make([]sql.NullFloat64, len(Metrics))
	for i, m := range Metrics {
		v, ok := m.value(p)
		out[i] = sql.NullFloat64{Float64: v, Valid: ok}
	}
	return out
}

// position is the league position of the participant's teamPosition, empty
// when Riot gave none.
func (p participant) position() league.Position {
	if l := slices.IndexFunc(lanes, func(l lane) bool { return l.teamPosition == p.TeamPosition }); l >= 0 {
		return lanes[l].position
	}
	return ""
}

// lane pairs a match-v5 teamPosition with the league position.
type lane struct {
	teamPosition string
	position     league.Position
}

// lanes in roster order. A substitute has no lane.
var lanes = []lane{
	{"TOP", "top"}, {"JUNGLE", "jungle"}, {"MIDDLE", "mid"}, {"BOTTOM", "bot"}, {"UTILITY", "support"},
}

// laneIndex is p's index in lanes, or -1 when p is not a lane.
func laneIndex(p league.Position) int {
	return slices.IndexFunc(lanes, func(l lane) bool { return l.position == p })
}

// game is one card_games row: one account's inputs from one stored match.
type game struct {
	puuid    string
	matchID  string
	queueID  int
	usable   bool
	position league.Position // empty when Riot gave none
	p        participant
	values   []sql.NullFloat64 // per Metrics entry
}

// decodeMatch decodes a match-v5 detail and reports whether its games are
// usable: readable, not a remake (remake is riot_matches.remake) and not
// unfinished.
func decodeMatch(detail []byte, remake bool) (matchDetail, bool) {
	var m matchDetail
	usable := json.Unmarshal(detail, &m) == nil && !remake && !m.remake()
	return m, usable
}

// deriveGames returns the card_games rows of puuids in one stored match.
// detail is the decompressed match-v5 JSON; remake is riot_matches.remake.
// An account is unusable in a remake, an unfinished game, a game it is not
// in, or an unreadable detail.
func deriveGames(matchID string, queueID int, remake bool, detail []byte, puuids []string) []game {
	m, usable := decodeMatch(detail, remake)
	out := make([]game, 0, len(puuids))
	for _, puuid := range puuids {
		g := game{puuid: puuid, matchID: matchID, queueID: queueID}
		i := slices.IndexFunc(m.Info.Participants, func(p participant) bool { return p.PUUID == puuid })
		if usable && i >= 0 && m.Info.Participants[i].TimePlayed > 0 {
			g.usable = true
			g.p = m.Info.Participants[i]
			g.position = g.p.position()
			g.values = g.p.values()
		}
		out = append(out, g)
	}
	return out
}

// Row is one game's scoring inputs for one player: what a view aggregates,
// with the game's result and champion, which the role views count.
type Row struct {
	PUUID    string
	Position league.Position // empty when the game gave none
	Minutes  float64         // time played
	Win      bool
	Champion Champion
	Values   []sql.NullFloat64
}

// DeriveMatch returns a Row for every usable participant of a match-v5
// detail, with the formulas of card_games: the benchmarks generator's
// reference population. None for a remake, an unfinished game or an
// unreadable detail.
func DeriveMatch(detail []byte) []Row {
	m, usable := decodeMatch(detail, false)
	if !usable {
		return nil
	}
	var out []Row
	for _, p := range m.Info.Participants {
		if p.TimePlayed > 0 {
			out = append(out, Row{PUUID: p.PUUID, Position: p.position(), Minutes: float64(p.TimePlayed) / 60,
				Win: p.Win, Champion: ChampionOf(p.ChampionID, p.ChampionName), Values: p.values()})
		}
	}
	return out
}

// remake reports a remade or unfinished game: an early surrender, or an
// endOfGameResult other than GameComplete. A missing endOfGameResult is
// unknown and does not drop the game.
func (m matchDetail) remake() bool {
	if r := m.Info.EndOfGameResult; r != "" && r != "GameComplete" {
		return true
	}
	return slices.ContainsFunc(m.Info.Participants, func(p participant) bool {
		return p.GameEndedInEarlySurrender || p.TeamEarlySurrendered
	})
}
