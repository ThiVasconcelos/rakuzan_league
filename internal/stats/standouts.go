package stats

import (
	"context"
	"database/sql"
	"fmt"
	"math"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Standouts (docs/players.md, Stats views, phase 4 — item 5): in a
// championship game, the line that stands out on the winning side and the
// one on the losing side. Each line is scored against the league's mean at
// its position — a support stands out among supports — so the score is a
// ratio: 1 = the league's mean there. Positive only: the loser's standout
// is the best of a lost game, never a worst list.

// Standout is a game's standout on one side.
type Standout struct {
	PlayerID int64   `json:"playerId"`
	Score    float64 `json:"score"` // the mean of the line's ratios to the league's means, 2 decimals
}

// GameStandouts is a game's two standouts; a side with no scored line has
// none.
type GameStandouts struct {
	Win  *Standout `json:"win"`
	Loss *Standout `json:"loss"`
}

// A ratio never counts for more than this: one 0-death game is not worth
// ten.
const standoutCap = 3

// A nudge added to both deaths per minute before dividing, so 0 deaths
// stays finite (0.02/min: one death in 50 minutes).
const deathsNudge = 0.02

// positionMeans is the league's mean of the scoreboard metrics at one
// position, from the counting lines of players there.
type positionMeans struct {
	players                                                                          int
	killParticipation, damageShare, csPerMin, goldPerMin, visionPerMin, deathsPerMin float64
}

// BuildStandouts returns the standouts of a series' games by game number.
// A line is scored only where the league has means at its position
// (minReferencePlayers players with counting games there).
func BuildStandouts(ctx context.Context, db *sql.DB, seriesID int64) (map[int]GameStandouts, error) {
	games, err := league.Games(ctx, db, seriesID)
	if err != nil {
		return nil, err
	}
	out := make(map[int]GameStandouts, len(games))
	if len(games) == 0 {
		return out, nil
	}
	means, err := leagueMeans(ctx, db, seriesID)
	if err != nil {
		return nil, err
	}
	for _, g := range games {
		var st GameStandouts
		for _, l := range g.Lines {
			m, ok := means[l.Position]
			if !ok || m.players < minReferencePlayers || g.Duration <= 0 {
				continue
			}
			score := lineScore(l, g.Duration, m)
			side := &st.Loss
			if l.TeamID == g.WinnerTeamID {
				side = &st.Win
			}
			if *side == nil || score > (*side).Score || (score == (*side).Score && l.PlayerID < (*side).PlayerID) {
				*side = &Standout{PlayerID: l.PlayerID, Score: score}
			}
		}
		out[g.Number] = st
	}
	return out, nil
}

// lineScore is the mean of a line's ratios to the league's means: kill
// participation, damage share, CS, gold and vision per minute above the
// mean count for more; deaths per minute below it do. Each ratio is capped.
func lineScore(l league.GameLine, duration int, m positionMeans) float64 {
	minutes := float64(duration) / 60
	var ratios []float64
	add := func(value, mean float64) {
		if mean > 0 {
			ratios = append(ratios, math.Min(value/mean, standoutCap))
		}
	}
	if l.KillParticipation != nil {
		add(*l.KillParticipation, m.killParticipation)
	}
	if l.DamageShare != nil {
		add(*l.DamageShare, m.damageShare)
	}
	add(float64(l.CS)/minutes, m.csPerMin)
	add(float64(l.Gold)/minutes, m.goldPerMin)
	add(float64(l.VisionScore)/minutes, m.visionPerMin)
	ratios = append(ratios, math.Min((m.deathsPerMin+deathsNudge)/(float64(l.Deaths)/minutes+deathsNudge), standoutCap))
	total := 0.0
	for _, r := range ratios {
		total += r
	}
	return round(total/float64(len(ratios)), 2)
}

// leagueMeans returns the league's means by position in the season of a
// series, from the counting lines (leagueCounts).
func leagueMeans(ctx context.Context, db *sql.DB, seriesID int64) (map[league.Position]positionMeans, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT sgp.position, COUNT(DISTINCT sgp.player_id),
			COALESCE(AVG(sgp.kill_participation), 0), COALESCE(AVG(sgp.damage_share), 0),
			AVG(sgp.cs * 60.0 / g.duration), AVG(sgp.gold * 60.0 / g.duration),
			AVG(sgp.vision_score * 60.0 / g.duration), AVG(sgp.deaths * 60.0 / g.duration)
		FROM series_game_players sgp`+leagueJoins+`
		WHERE st.season_id = (SELECT s2.season_id FROM series se2 JOIN stages s2 ON s2.id = se2.stage_id WHERE se2.id = ?)`+leagueCounts+`
		GROUP BY sgp.position`, seriesID)
	if err != nil {
		return nil, fmt.Errorf("load league means: %w", err)
	}
	defer rows.Close()
	out := map[league.Position]positionMeans{}
	for rows.Next() {
		var (
			position string
			m        positionMeans
		)
		if err := rows.Scan(&position, &m.players, &m.killParticipation, &m.damageShare, &m.csPerMin, &m.goldPerMin,
			&m.visionPerMin, &m.deathsPerMin); err != nil {
			return nil, err
		}
		out[league.Position(position)] = m
	}
	return out, rows.Err()
}
