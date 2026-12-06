package stats

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Championship stats (docs/players.md, Stats views, phase 4 — item 10):
// the season's counting championship games by role, and the champion
// meta — in a neutral order, by games or by name, never by win rate, and
// never a worst list (docs/riot_data.md, Riot policy constraints).

// ChampionshipStats is the JSON body of GET /api/championship/stats.
type ChampionshipStats struct {
	Games     int            `json:"games"`     // counting championship games
	ByRole    []RoleStats    `json:"byRole"`    // the five lanes, top to support
	Champions []MetaChampion `json:"champions"` // every champion picked: most games first, then by name
}

// RoleStats is what a lane's lines average to: per game for kills, deaths
// and assists; per minute over the lane's total minutes for the rates (a
// short game weighs less); kill participation the mean where known.
type RoleStats struct {
	Position          league.Position `json:"position"`
	Lines             int             `json:"lines"`   // player-games at the lane
	Players           int             `json:"players"` // who played there
	Kills             float64         `json:"kills"`
	Deaths            float64         `json:"deaths"`
	Assists           float64         `json:"assists"`
	CSPerMin          float64         `json:"csPerMin"`
	DamagePerMin      float64         `json:"damagePerMin"`
	GoldPerMin        float64         `json:"goldPerMin"`
	VisionPerMin      float64         `json:"visionPerMin"`
	KillParticipation *float64        `json:"killParticipation"` // 0–1; nil when no line knew it
}

// MetaChampion is one champion of the meta: its games, wins, who played
// it and where.
type MetaChampion struct {
	Champion  cards.Champion  `json:"champion"`
	Games     int             `json:"games"`
	Wins      int             `json:"wins"`
	Players   int             `json:"players"`
	Positions []PositionGames `json:"positions"` // most games first
}

// PositionGames is a lane with games at it.
type PositionGames struct {
	Position league.Position `json:"position"`
	Games    int             `json:"games"`
}

// metaLanes is the order the lanes are told in.
var metaLanes = []league.Position{"top", "jungle", "mid", "bot", "support"}

// BuildChampionshipStats reads every counting line of the current season
// (the games the records read, stats.BuildLeagueRecords).
func BuildChampionshipStats(ctx context.Context, db *sql.DB) (ChampionshipStats, error) {
	out := ChampionshipStats{ByRole: []RoleStats{}, Champions: []MetaChampion{}}
	seasonID, err := league.CurrentSeasonID(ctx, db)
	if errors.Is(err, league.ErrNoSeason) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT g.id, sgp.player_id, sgp.position, sgp.champion_id, COALESCE(cg.champion_name, ''),
			g.duration, g.winner_team_id = sgp.team_id,
			sgp.kills, sgp.deaths, sgp.assists, sgp.cs, sgp.gold, sgp.damage, sgp.vision_score, sgp.kill_participation
		FROM series_game_players sgp`+leagueJoins+`
		LEFT JOIN card_games cg ON cg.match_id = g.match_id AND cg.puuid = sgp.puuid AND cg.usable = 1
		WHERE st.season_id = ?`+leagueCounts, seasonID)
	if err != nil {
		return out, fmt.Errorf("load championship lines for stats: %w", err)
	}
	defer rows.Close()
	type roleSums struct {
		lines                             int
		players                           map[int64]bool
		kills, deaths, assists            float64
		cs, damage, gold, vision, minutes float64
		kpSum                             float64
		kpKnown                           int
	}
	type champSums struct {
		name      string
		games     int
		wins      int
		players   map[int64]bool
		positions map[league.Position]int
	}
	roles := map[league.Position]*roleSums{}
	champs := map[int]*champSums{}
	games := map[int64]bool{}
	for rows.Next() {
		var (
			gameID, playerID                                 int64
			position                                         league.Position
			championID                                       int
			championName                                     string
			duration                                         int
			win                                              bool
			kills, deaths, assists, cs, gold, damage, vision int
			kp                                               sql.NullFloat64
		)
		if err := rows.Scan(&gameID, &playerID, &position, &championID, &championName, &duration, &win,
			&kills, &deaths, &assists, &cs, &gold, &damage, &vision, &kp); err != nil {
			return out, err
		}
		games[gameID] = true
		r := roles[position]
		if r == nil {
			r = &roleSums{players: map[int64]bool{}}
			roles[position] = r
		}
		r.lines++
		r.players[playerID] = true
		r.kills += float64(kills)
		r.deaths += float64(deaths)
		r.assists += float64(assists)
		r.cs += float64(cs)
		r.damage += float64(damage)
		r.gold += float64(gold)
		r.vision += float64(vision)
		r.minutes += float64(duration) / 60
		if kp.Valid {
			r.kpSum += kp.Float64
			r.kpKnown++
		}
		c := champs[championID]
		if c == nil {
			c = &champSums{name: championName, players: map[int64]bool{}, positions: map[league.Position]int{}}
			champs[championID] = c
		}
		c.games++
		if win {
			c.wins++
		}
		c.players[playerID] = true
		c.positions[position]++
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	out.Games = len(games)
	for _, lane := range metaLanes {
		r := roles[lane]
		if r == nil {
			out.ByRole = append(out.ByRole, RoleStats{Position: lane})
			continue
		}
		n := float64(r.lines)
		rs := RoleStats{Position: lane, Lines: r.lines, Players: len(r.players),
			Kills: round(r.kills/n, 1), Deaths: round(r.deaths/n, 1), Assists: round(r.assists/n, 1)}
		if r.minutes > 0 {
			rs.CSPerMin = round(r.cs/r.minutes, 2)
			rs.DamagePerMin = round(r.damage/r.minutes, 0)
			rs.GoldPerMin = round(r.gold/r.minutes, 0)
			rs.VisionPerMin = round(r.vision/r.minutes, 2)
		}
		if r.kpKnown > 0 {
			v := round(r.kpSum/float64(r.kpKnown), 3)
			rs.KillParticipation = &v
		}
		out.ByRole = append(out.ByRole, rs)
	}
	for key, c := range champs {
		m := MetaChampion{Champion: cards.ChampionOf(key, c.name), Games: c.games, Wins: c.wins, Players: len(c.players),
			Positions: []PositionGames{}}
		for _, lane := range metaLanes {
			if n := c.positions[lane]; n > 0 {
				m.Positions = append(m.Positions, PositionGames{Position: lane, Games: n})
			}
		}
		slices.SortStableFunc(m.Positions, func(a, b PositionGames) int { return b.Games - a.Games })
		out.Champions = append(out.Champions, m)
	}
	slices.SortFunc(out.Champions, func(a, b MetaChampion) int {
		if a.Games != b.Games {
			return b.Games - a.Games
		}
		return strings.Compare(a.Champion.Name, b.Champion.Name)
	})
	return out, nil
}
