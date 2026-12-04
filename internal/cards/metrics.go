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
	Vision    Axis = "vision"
	EarlyGame Axis = "earlyGame"
	Precision Axis = "precision"
	Evasion   Axis = "evasion"
)

// Axes in radar order.
var Axes = []Axis{Fighting, Damage, Survival, Farming, Vision, EarlyGame, Precision, Evasion}

// metric is one per-game input of an axis, stored in a card_games column.
// value reports false when the game does not tell (a missing challenges key).
type metric struct {
	column        string
	axis          Axis
	lowerIsBetter bool
	value         func(p participant) (float64, bool)
}

// metrics are the radar inputs. Formulas: docs/riot_data.md, "Card formulas".
var metrics = []metric{
	{"takedowns_per_min", Fighting, false, func(p participant) (float64, bool) { return p.perMin(float64(p.Kills + p.Assists)), true }},
	{"kill_participation", Fighting, false, func(p participant) (float64, bool) { return p.Challenges.KillParticipation.get() }},
	{"damage_per_min", Damage, false, func(p participant) (float64, bool) { return p.perMin(float64(p.TotalDamageDealtToChampions)), true }},
	{"damage_share", Damage, false, func(p participant) (float64, bool) { return p.Challenges.TeamDamagePercentage.get() }},
	{"deaths_per_min", Survival, true, func(p participant) (float64, bool) { return p.perMin(float64(p.Deaths)), true }},
	{"dead_share", Survival, true, func(p participant) (float64, bool) {
		return float64(p.TotalTimeSpentDead) / float64(p.TimePlayed), true
	}},
	{"cs_per_min", Farming, false, func(p participant) (float64, bool) { return p.perMin(float64(p.cs())), true }},
	{"gold_per_min", Farming, false, func(p participant) (float64, bool) { return p.perMin(float64(p.GoldEarned)), true }},
	{"vision_per_min", Vision, false, func(p participant) (float64, bool) { return p.perMin(float64(p.VisionScore)), true }},
	{"control_wards_per_min", Vision, false, func(p participant) (float64, bool) { return p.perMin(float64(p.DetectorWardsPlaced)), true }},
	{"wards_killed_per_min", Vision, false, func(p participant) (float64, bool) { return p.perMin(float64(p.WardsKilled)), true }},
	{"cs_at_10", EarlyGame, false, func(p participant) (float64, bool) {
		laneCS, okLane := p.Challenges.LaneMinionsFirst10Minutes.get()
		jungleCS, okJungle := p.Challenges.JungleCsBefore10Minutes.get()
		return laneCS + jungleCS, okLane && okJungle
	}},
	{"max_cs_lead", EarlyGame, false, func(p participant) (float64, bool) { return p.Challenges.MaxCsAdvantageOnLaneOpponent.get() }},
	{"laning_lead", EarlyGame, false, func(p participant) (float64, bool) { return p.Challenges.LaningPhaseGoldExpAdvantage.get() }},
	{"skillshots_hit_per_min", Precision, false, func(p participant) (float64, bool) { return p.challengePerMin(p.Challenges.SkillshotsHit) }},
	{"early_skillshots_hit", Precision, false, func(p participant) (float64, bool) { return p.Challenges.LandSkillShotsEarlyGame.get() }},
	{"skillshots_dodged_per_min", Evasion, false, func(p participant) (float64, bool) { return p.challengePerMin(p.Challenges.SkillshotsDodged) }},
	{"quick_dodges_per_min", Evasion, false, func(p participant) (float64, bool) { return p.challengePerMin(p.Challenges.DodgeSkillShotsSmallWindow) }},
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
	values   []sql.NullFloat64 // per metrics entry
}

// deriveGames returns the card_games rows of puuids in one stored match.
// detail is the decompressed match-v5 JSON; remake is riot_matches.remake.
// An account is unusable in a remake, an unfinished game, a game it is not
// in, or an unreadable detail.
func deriveGames(matchID string, queueID int, remake bool, detail []byte, puuids []string) []game {
	var m matchDetail
	usable := json.Unmarshal(detail, &m) == nil && !remake && !m.remake()
	out := make([]game, 0, len(puuids))
	for _, puuid := range puuids {
		g := game{puuid: puuid, matchID: matchID, queueID: queueID}
		i := slices.IndexFunc(m.Info.Participants, func(p participant) bool { return p.PUUID == puuid })
		if usable && i >= 0 && m.Info.Participants[i].TimePlayed > 0 {
			g.usable = true
			g.p = m.Info.Participants[i]
			if l := slices.IndexFunc(lanes, func(l lane) bool { return l.teamPosition == g.p.TeamPosition }); l >= 0 {
				g.position = lanes[l].position
			}
			g.values = make([]sql.NullFloat64, len(metrics))
			for j, mt := range metrics {
				v, ok := mt.value(g.p)
				g.values[j] = sql.NullFloat64{Float64: v, Valid: ok}
			}
		}
		out = append(out, g)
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
