package stats

import (
	"encoding/json"
	"fmt"
	"slices"
)

// detailsVersion versions the card_game_details derivation. Bump it when a
// per-game formula below changes: Sync then derives every row again.
// 2: laneGoldDiff and teamGoldDiff (docs/players.md, Stats views — item 4).
// 3: opponentChampionId, the lane opponent's champion (item 12).
const detailsVersion = 3

// fields is a decoded match-v5 object (a participant, its challenges, a
// team's objectives): numbers as float64, flags as bool. A key the game
// does not carry is unknown, never 0 (docs/riot_data.md, Per-game data).
type fields map[string]any

// num returns a number or flag (1 or 0) and whether the key is known.
func (f fields) num(key string) (float64, bool) {
	switch v := f[key].(type) {
	case float64:
		return v, true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

// player is one participant of a decoded match, with what its sources read.
type player struct {
	fields
	challenges fields
	objectives map[string]float64 // the team's objective kills by name (tower, dragon, …)
	minutes    float64            // timePlayed / 60
	// End-of-game gold against the lane opponent (the other team's player
	// at the same position) and the team's against the other team's; nil
	// when a side's gold is unknown. The one place another participant's
	// number reaches a row — as a difference per game, never averaged
	// (docs/players.md, Stats views — item 4).
	laneGoldDiff, teamGoldDiff *float64
	// The lane opponent's championId (the other team's player at the same
	// position): the ranked matchups (docs/players.md, Stats views — item
	// 12). The one other thing of another participant a row keeps.
	opponentChampion *float64
}

// known reads an optional value of a player.
func known(get func(p player) *float64) source {
	return func(p player) (float64, bool) {
		if v := get(p); v != nil {
			return *v, true
		}
		return 0, false
	}
}

// goldSeat is what the gold differences and the lane opponent need from
// every participant.
type goldSeat struct {
	PUUID        string   `json:"puuid"`
	TeamID       float64  `json:"teamId"`
	TeamPosition string   `json:"teamPosition"`
	GoldEarned   *float64 `json:"goldEarned"`
	ChampionID   *float64 `json:"championId"`
}

// laneOpponent is the seat of s's lane opponent: the other team's player
// at the same position; -1 without one.
func laneOpponent(seats []goldSeat, s goldSeat) int {
	if s.TeamPosition == "" {
		return -1
	}
	return slices.IndexFunc(seats, func(o goldSeat) bool { return o.TeamPosition == s.TeamPosition && o.TeamID != s.TeamID })
}

// opponentChampions returns each participant's lane opponent's championId,
// by PUUID, where both are known.
func opponentChampions(seats []goldSeat) map[string]*float64 {
	out := make(map[string]*float64, len(seats))
	for _, s := range seats {
		if o := laneOpponent(seats, s); o >= 0 && seats[o].ChampionID != nil {
			id := *seats[o].ChampionID
			out[s.PUUID] = &id
		}
	}
	return out
}

// goldDiffs returns each participant's end-of-game gold differences, by
// PUUID: the lane one when both lane players' gold is known, the team one
// when every participant's is.
func goldDiffs(seats []goldSeat) map[string][2]*float64 {
	teamGold := map[float64]float64{}
	allKnown := true
	for _, s := range seats {
		if s.GoldEarned == nil {
			allKnown = false
			continue
		}
		teamGold[s.TeamID] += *s.GoldEarned
	}
	out := make(map[string][2]*float64, len(seats))
	for _, s := range seats {
		var lane, team *float64
		if s.GoldEarned != nil {
			if o := laneOpponent(seats, s); o >= 0 && seats[o].GoldEarned != nil {
				d := *s.GoldEarned - *seats[o].GoldEarned
				lane = &d
			}
		}
		if allKnown && len(teamGold) == 2 {
			d := teamGold[s.TeamID]
			for id, g := range teamGold {
				if id != s.TeamID {
					d -= g
				}
			}
			team = &d
		}
		out[s.PUUID] = [2]*float64{lane, team}
	}
	return out
}

// source reads one per-game value of a player; false means unknown.
type source func(p player) (float64, bool)

func field(key string) source { return func(p player) (float64, bool) { return p.num(key) } }
func challenge(key string) source {
	return func(p player) (float64, bool) { return p.challenges.num(key) }
}

// perMin divides s by the minutes played.
func perMin(s source) source {
	return func(p player) (float64, bool) {
		v, ok := s(p)
		return v / p.minutes, ok
	}
}

// sum adds sources; it is known when all of them are.
func sum(ss ...source) source {
	return func(p player) (float64, bool) {
		total := 0.0
		for _, s := range ss {
			v, ok := s(p)
			if !ok {
				return 0, false
			}
			total += v
		}
		return total, true
	}
}

// either is 1 when a or b is set (two 0/1 flags); known when both are.
func either(a, b source) source {
	return func(p player) (float64, bool) {
		x, okA := a(p)
		y, okB := b(p)
		return max(x, y), okA && okB
	}
}

// at keeps s only in games at one of the teamPositions; elsewhere unknown.
func at(s source, positions ...string) source {
	return func(p player) (float64, bool) {
		pos, _ := p.fields["teamPosition"].(string)
		for _, want := range positions {
			if pos == want {
				return s(p)
			}
		}
		return 0, false
	}
}

// teamShare is s over the team's kills of the named objectives; unknown
// when the team has none.
func teamShare(s source, objectives ...string) source {
	return func(p player) (float64, bool) {
		v, ok := s(p)
		total := 0.0
		for _, o := range objectives {
			total += p.objectives[o]
		}
		if !ok || total == 0 {
			return 0, false
		}
		return v / total, true
	}
}

// dragonSoul is 1 when the team took 4 or more elemental dragons, the
// soul: its dragon kills minus its elder kills (an approximation).
func dragonSoul(p player) (float64, bool) {
	elders, ok := p.challenges.num("teamElderDragonKills")
	if _, known := p.objectives["dragon"]; !ok || !known {
		return 0, false
	}
	if p.objectives["dragon"]-elders >= 4 {
		return 1, true
	}
	return 0, true
}

// Raw damage amounts behind the damage-type shares (ratios of totals).
const (
	keyPhysicalDamage = "physicalDamage"
	keyMagicDamage    = "magicDamage"
	keyTrueDamage     = "trueDamage"
)

// perGame derives every card_game_details value: the detail stats that are
// not card_games columns (the radar inputs and early skillshots hit,
// derived by internal/cards), plus the raw amounts the ratio stats sum. Formulas:
// docs/riot_data.md, Details. Integrity flags and pings are never read.
var perGame = []struct {
	key string
	src source
}{
	// combat
	{"kills", field("kills")},
	{"deaths", field("deaths")},
	{"assists", field("assists")},
	{"doubleKills", field("doubleKills")},
	{"tripleKills", field("tripleKills")},
	{"quadraKills", field("quadraKills")},
	{"pentaKills", field("pentaKills")},
	{"firstBlood", either(field("firstBloodKill"), field("firstBloodAssist"))},
	{"soloKills", challenge("soloKills")},
	{"outnumberedKills", challenge("outnumberedKills")},
	{"pickKillsWithAlly", challenge("pickKillWithAlly")},
	{"immobilizeAndKill", challenge("immobilizeAndKillWithAlly")},
	{"killsNearEnemyTurret", challenge("killsNearEnemyTurret")},
	{"killsUnderOwnTurret", challenge("killsUnderOwnTurret")},
	{"aces", challenge("fullTeamTakedown")},
	{"perfectGames", challenge("perfectGame")},
	{"ccPerMin", perMin(field("timeCCingOthers"))},
	{"immobilizationsPerMin", perMin(challenge("enemyChampionImmobilizations"))},
	{"castsQ", perMin(field("spell1Casts"))},
	{"castsW", perMin(field("spell2Casts"))},
	{"castsE", perMin(field("spell3Casts"))},
	{"castsR", perMin(field("spell4Casts"))},
	{"summonerCasts", sum(field("summoner1Casts"), field("summoner2Casts"))},
	// damage
	{"damage", field("totalDamageDealtToChampions")},
	{keyPhysicalDamage, field("physicalDamageDealtToChampions")},
	{keyMagicDamage, field("magicDamageDealtToChampions")},
	{keyTrueDamage, field("trueDamageDealtToChampions")},
	{"buildingDamagePerMin", perMin(field("damageDealtToBuildings"))},
	{"epicMonsterDamagePerMin", perMin(field("damageDealtToEpicMonsters"))},
	// survival
	{"damageTakenPerMin", perMin(field("totalDamageTaken"))},
	{"mitigatedPerMin", perMin(field("damageSelfMitigated"))},
	{"damageTakenShare", challenge("damageTakenOnTeamPercentage")},
	{"healPerMin", perMin(field("totalHeal"))},
	{"timeDead", field("totalTimeSpentDead")},
	{"longestAlive", field("longestTimeSpentLiving")},
	{"lowHpSurvivals", challenge("survivedSingleDigitHpCount")},
	{"ccSurvivals", challenge("survivedThreeImmobilizesInFight")},
	{"bigHitSurvivals", challenge("tookLargeDamageSurvived")},
	// team
	{"allyHealPerMin", perMin(field("totalHealsOnTeammates"))},
	{"allyShieldPerMin", perMin(field("totalDamageShieldedOnTeammates"))},
	{"saves", challenge("saveAllyFromDeath")},
	{"supportQuest", at(challenge("completeSupportQuestInTime"), "UTILITY")},
	// farm
	{"laneCsPerMin", perMin(field("totalMinionsKilled"))},
	{"jungleCsPerMin", perMin(field("neutralMinionsKilled"))},
	{"gold", field("goldEarned")},
	{"bountyGold", challenge("bountyGold")},
	{"enemyJungleCs", field("totalEnemyJungleMinionsKilled")},
	{"buffsStolen", challenge("buffsStolen")},
	{"scuttles", challenge("scuttleCrabKills")},
	// vision
	{"visionScore", field("visionScore")},
	{"wardsPlacedPerMin", perMin(field("wardsPlaced"))},
	{"controlWardsBought", field("visionWardsBoughtInGame")},
	{"controlWardsPlaced", field("detectorWardsPlaced")},
	{"visionVsLaneOpponent", challenge("visionScoreAdvantageLaneOpponent")},
	// objectives
	{"turretTakedowns", field("turretTakedowns")},
	{"plates", challenge("turretPlatesTaken")},
	{"firstTower", either(field("firstTowerKill"), field("firstTowerAssist"))},
	{"inhibitorTakedowns", field("inhibitorTakedowns")},
	{"nexusTakedowns", field("nexusTakedowns")},
	{"dragonTakedowns", challenge("dragonTakedowns")},
	{"dragonSoul", dragonSoul},
	{"elders", challenge("teamElderDragonKills")},
	{"baronTakedowns", challenge("baronTakedowns")},
	{"heraldTakedowns", challenge("riftHeraldTakedowns")},
	{"voidgrubs", challenge("voidMonsterKill")},
	{"turretShare", teamShare(field("turretTakedowns"), "tower")},
	{"epicShare", teamShare(
		sum(challenge("dragonTakedowns"), challenge("baronTakedowns"), challenge("riftHeraldTakedowns")),
		"dragon", "baron", "riftHerald")},
	{"steals", sum(field("objectivesStolen"), field("objectivesStolenAssists"))},
	// early
	{"maxLevelLead", challenge("maxLevelLeadLaneOpponent")},
	{"aheadEarlyLaning", challenge("earlyLaningPhaseGoldExpAdvantage")},
	{"levelOneTakedowns", challenge("takedownsBeforeJungleMinionSpawn")},
	{"gankKills", at(challenge("killsOnLanersEarlyJungleAsJungler"), "JUNGLE")},
	{"roamKills", at(challenge("killsOnOtherLanesEarlyJungleAsLaner"), "TOP", "MIDDLE", "BOTTOM", "UTILITY")},
	// end of game
	{"laneGoldDiff", known(func(p player) *float64 { return p.laneGoldDiff })},
	{"teamGoldDiff", known(func(p player) *float64 { return p.teamGoldDiff })},
	// the lane opponent
	{keyOpponentChampion, known(func(p player) *float64 { return p.opponentChampion })},
}

// match is the part of a match-v5 detail the detail stats read. Each
// participant stays raw until it is wanted: decoding all ten into maps is
// most of the time.
type match struct {
	Info struct {
		Participants []json.RawMessage `json:"participants"`
		Teams        []struct {
			TeamID     float64 `json:"teamId"`
			Objectives map[string]struct {
				Kills float64 `json:"kills"`
			} `json:"objectives"`
		} `json:"teams"`
	} `json:"info"`
}

// DetailStats returns the per-game detail stats (the card_game_details
// values) of the participants of a match-v5 detail who played, by PUUID:
// those in puuids, or every one when puuids is nil. The caller applies the
// remake rule (docs/riot_data.md, Per-game data).
func DetailStats(detail []byte, puuids []string) (map[string]map[string]float64, error) {
	var m match
	if err := json.Unmarshal(detail, &m); err != nil {
		return nil, fmt.Errorf("decode match: %w", err)
	}
	teams := map[float64]map[string]float64{}
	for _, t := range m.Info.Teams {
		kills := map[string]float64{}
		for name, o := range t.Objectives {
			kills[name] = o.Kills
		}
		teams[t.TeamID] = kills
	}
	seats := make([]goldSeat, 0, len(m.Info.Participants))
	for _, raw := range m.Info.Participants {
		var s goldSeat
		if json.Unmarshal(raw, &s) == nil && s.PUUID != "" {
			seats = append(seats, s)
		}
	}
	gold := goldDiffs(seats)
	opponents := opponentChampions(seats)
	out := map[string]map[string]float64{}
	for _, raw := range m.Info.Participants {
		var who struct {
			PUUID string `json:"puuid"`
		}
		if json.Unmarshal(raw, &who) != nil || who.PUUID == "" || (puuids != nil && !slices.Contains(puuids, who.PUUID)) {
			continue
		}
		var f fields
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, fmt.Errorf("decode participant: %w", err)
		}
		played, _ := f.num("timePlayed")
		if played <= 0 {
			continue
		}
		team, _ := f.num("teamId")
		challenges, _ := f["challenges"].(map[string]any)
		p := player{fields: f, challenges: challenges, objectives: teams[team], minutes: played / 60,
			laneGoldDiff: gold[who.PUUID][0], teamGoldDiff: gold[who.PUUID][1], opponentChampion: opponents[who.PUUID]}
		stats := make(map[string]float64, len(perGame))
		for _, d := range perGame {
			if v, ok := d.src(p); ok {
				stats[d.key] = v
			}
		}
		out[who.PUUID] = stats
	}
	return out, nil
}
