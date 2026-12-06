package stats

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// Records (docs/players.md, Stats views, phase 4 — item 2): a player's best
// single games in ranked, and the league's in the championship games that
// count. Positive records only — never a worst list (docs/riot_data.md,
// Riot policy constraints). A tie goes to the latest game.

// Record keys, the same for a player and for the league; pentakills is a
// player's total (its game: the latest one).
const (
	RecordKills      = "kills"
	RecordAssists    = "assists"
	RecordDamage     = "damage"
	RecordGold       = "gold"
	RecordCSPerMin   = "csPerMin"
	RecordVision     = "visionScore"
	RecordPentakills = "pentakills"
)

// RecordKeys is the order records are told in.
var RecordKeys = []string{RecordKills, RecordAssists, RecordDamage, RecordGold, RecordCSPerMin, RecordVision, RecordPentakills}

// PlayerRecords is the JSON body of GET /api/players/{id}/records: the
// player's ranked records since the API horizon. Since is the first ranked
// game's date (empty without one); a key with no game yet is absent.
type PlayerRecords struct {
	Since   string         `json:"since"`
	Games   int            `json:"games"`
	Records []PlayerRecord `json:"records"`
}

type PlayerRecord struct {
	Key   string     `json:"key"`
	Value float64    `json:"value"`
	Game  RecordGame `json:"game"`
}

// RecordGame is the game a record was set in; never another participant's
// data.
type RecordGame struct {
	MatchID  string         `json:"matchId"`
	Queue    string         `json:"queue"` // "solo" | "flex"
	PlayedAt string         `json:"playedAt"`
	Duration int            `json:"duration"` // seconds
	Position *string        `json:"position"`
	Champion cards.Champion `json:"champion"`
	Win      bool           `json:"win"`
}

// LeagueRecords is the JSON body of GET /api/records: the season's records
// in the championship games that count, one per key with a holder.
type LeagueRecords struct {
	Records []LeagueRecord `json:"records"`
}

type LeagueRecord struct {
	Key      string         `json:"key"`
	Value    float64        `json:"value"`
	Player   RecordPlayer   `json:"player"`
	Team     cards.Team     `json:"team"`
	Champion cards.Champion `json:"champion"`
	Position string         `json:"position"`
	Series   GameSeries     `json:"series"`
	PlayedAt string         `json:"playedAt"`
	Duration int            `json:"duration"` // seconds
}

type RecordPlayer struct {
	ID       int64  `json:"id"`
	Slug     string `json:"slug"`
	Nickname string `json:"nickname"`
}

// BuildPlayerRecords returns a player's ranked records: their usable solo
// and flex games, derived first like the details (for at most
// detailsSyncTime). No Riot account: no record.
func BuildPlayerRecords(ctx context.Context, db *sql.DB, playerID int64) (PlayerRecords, error) {
	out := PlayerRecords{Records: []PlayerRecord{}}
	puuid, err := syncPlayer(ctx, db, playerID)
	if err != nil || puuid == "" {
		return out, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT cg.match_id, cg.queue_id, rm.game_start, rm.game_duration, COALESCE(cg.position, ''),
			cg.champion_id, cg.champion_name, cg.win, cg.kills, cg.assists, cg.cs, COALESCE(cg.penta_kills, 0), d.stats
		FROM card_games cg
		JOIN riot_matches rm ON rm.match_id = cg.match_id`+gameJoins+`
		WHERE cg.puuid = ? AND cg.usable = 1 AND cg.queue_id IN (?, ?)
		ORDER BY rm.game_start, cg.match_id`, puuid, riot.QueueRankedSolo, riot.QueueRankedFlex)
	if err != nil {
		return out, fmt.Errorf("load ranked games for records: %w", err)
	}
	defer rows.Close()
	best := map[string]PlayerRecord{}
	pentakills := 0
	for rows.Next() {
		var (
			g                         RecordGame
			queueID, championID       int
			championName, position    string
			kills, assists, cs, penta int
			details                   sql.NullString
		)
		if err := rows.Scan(&g.MatchID, &queueID, &g.PlayedAt, &g.Duration, &position, &championID, &championName,
			&g.Win, &kills, &assists, &cs, &penta, &details); err != nil {
			return out, err
		}
		g.Queue = "solo"
		if queueID == riot.QueueRankedFlex {
			g.Queue = "flex"
		}
		if position != "" {
			g.Position = &position
		}
		g.Champion = cards.ChampionOf(championID, championName)
		if out.Games == 0 {
			out.Since = g.PlayedAt
		}
		out.Games++
		values, _, err := decodeGame(details, sql.NullString{})
		if err != nil {
			return out, err
		}
		// Later games win ties: the newest record stands.
		keep := func(key string, value float64) {
			if cur, ok := best[key]; !ok || value >= cur.Value {
				best[key] = PlayerRecord{Key: key, Value: value, Game: g}
			}
		}
		keep(RecordKills, float64(kills))
		keep(RecordAssists, float64(assists))
		if v, ok := values["damage"]; ok {
			keep(RecordDamage, math.Round(v))
		}
		if v, ok := values["gold"]; ok {
			keep(RecordGold, math.Round(v))
		}
		if v, ok := values["visionScore"]; ok {
			keep(RecordVision, math.Round(v))
		}
		if g.Duration > 0 {
			keep(RecordCSPerMin, round(float64(cs)/(float64(g.Duration)/60), 2))
		}
		if penta > 0 {
			pentakills += penta
			best[RecordPentakills] = PlayerRecord{Key: RecordPentakills, Value: float64(pentakills), Game: g}
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	for _, key := range RecordKeys {
		if r, ok := best[key]; ok {
			out.Records = append(out.Records, r)
		}
	}
	return out, nil
}

// BuildLeagueRecords returns the current season's records in the
// championship games that count (leagueCounts). No season: no record.
func BuildLeagueRecords(ctx context.Context, db *sql.DB) (LeagueRecords, error) {
	out := LeagueRecords{Records: []LeagueRecord{}}
	seasonID, err := league.CurrentSeasonID(ctx, db)
	if errors.Is(err, league.ErrNoSeason) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT sgp.player_id, p.nickname, tm.id, tm.tag, tm.name, tm.color, sgp.position, sgp.champion_id,
			COALESCE(cg.champion_name, ''), se.id, g.number, g.played_at, g.duration,
			sgp.kills, sgp.assists, sgp.cs, sgp.gold, sgp.damage, sgp.vision_score,
			o.id, o.tag, o.name, o.color
		FROM series_game_players sgp`+leagueJoins+`
		JOIN players p ON p.id = sgp.player_id
		JOIN teams tm ON tm.id = sgp.team_id
		JOIN teams o ON o.id = CASE WHEN se.team_a_id = sgp.team_id THEN se.team_b_id ELSE se.team_a_id END
		LEFT JOIN card_games cg ON cg.match_id = g.match_id AND cg.puuid = sgp.puuid AND cg.usable = 1
		WHERE st.season_id = ?`+leagueCounts+`
		ORDER BY g.played_at, g.id, sgp.player_id`, seasonID)
	if err != nil {
		return out, fmt.Errorf("load championship lines for records: %w", err)
	}
	defer rows.Close()
	best := map[string]LeagueRecord{}
	for rows.Next() {
		var (
			r                                        LeagueRecord
			championID                               int
			championName                             string
			kills, assists, cs, gold, damage, vision int
		)
		o := &r.Series.Opponent
		if err := rows.Scan(&r.Player.ID, &r.Player.Nickname, &r.Team.ID, &r.Team.Tag, &r.Team.Name, &r.Team.Color,
			&r.Position, &championID, &championName, &r.Series.ID, &r.Series.Game, &r.PlayedAt, &r.Duration,
			&kills, &assists, &cs, &gold, &damage, &vision, &o.ID, &o.Tag, &o.Name, &o.Color); err != nil {
			return out, err
		}
		if r.Team.TextColor, err = league.TagTextColor(r.Team.Color); err != nil {
			return out, err
		}
		if o.TextColor, err = league.TagTextColor(o.Color); err != nil {
			return out, err
		}
		r.Player.Slug = league.Slug(r.Player.Nickname)
		r.Champion = cards.ChampionOf(championID, championName)
		keep := func(key string, value float64) {
			if cur, ok := best[key]; !ok || value >= cur.Value {
				rec := r
				rec.Key, rec.Value = key, value
				best[key] = rec
			}
		}
		keep(RecordKills, float64(kills))
		keep(RecordAssists, float64(assists))
		keep(RecordDamage, float64(damage))
		keep(RecordGold, float64(gold))
		keep(RecordVision, float64(vision))
		if r.Duration > 0 {
			keep(RecordCSPerMin, round(float64(cs)/(float64(r.Duration)/60), 2))
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	for _, key := range RecordKeys {
		if r, ok := best[key]; ok {
			out.Records = append(out.Records, r)
		}
	}
	return out, nil
}
