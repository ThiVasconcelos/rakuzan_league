package stats

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// Game list limits (GET /api/players/{id}/games).
const (
	DefaultGames = 10
	MaxGames     = 20
)

// GameList is the JSON body of GET /api/players/{id}/games, mirrored by
// web/src/players/api.ts.
// Offset and Total page the list (docs/players.md, Stats views — item 8):
// Games are the Total's games from Offset, newest first.
type GameList struct {
	View   View      `json:"view"`
	Games  []GameRow `json:"games"`
	Offset int       `json:"offset"`
	Total  int       `json:"total"`
}

// GameRow is one game of a player, in one shape for ranked and championship
// games (docs/riot_data.md, Per-game rows). It never carries a Riot ID or
// another participant's data. Percentages have one decimal; null is
// unknown.
type GameRow struct {
	MatchID           *string        `json:"matchId"` // null: a typed scoreboard
	Source            string         `json:"source"`  // "riot" | "manual"
	Queue             string         `json:"queue"`   // "solo" | "flex" | "league"
	Series            *GameSeries    `json:"series"`
	PlayedAt          string         `json:"playedAt"` // RFC 3339 UTC
	Duration          int            `json:"duration"` // seconds
	Position          *string        `json:"position"`
	Champion          cards.Champion `json:"champion"`
	Win               bool           `json:"win"`
	Kills             int            `json:"kills"`
	Deaths            int            `json:"deaths"`
	Assists           int            `json:"assists"`
	CS                int            `json:"cs"`
	Gold              *int           `json:"gold"`
	Damage            *int           `json:"damage"`
	VisionScore       *int           `json:"visionScore"`
	KillParticipation *float64       `json:"killParticipation"`
	DamageShare       *float64       `json:"damageShare"`
	CSAt10            *float64       `json:"csAt10"`
	Timeline          *GameLane      `json:"timeline"`
	Badges            []Badge        `json:"badges"`  // positive badges the game earned, never empty-nil
	EndGold           *EndGold       `json:"endGold"` // end-of-game gold differences; null when neither is known
}

// EndGold is a game's gold at its end against the lane opponent and the
// team's against the other team's (docs/players.md, Stats views — item 4):
// ranked from the detail stats, championship from the lines. Per game
// only, never averaged across games.
type EndGold struct {
	Lane *int `json:"lane"`
	Team *int `json:"team"`
}

// endGold builds a row's EndGold from two optional differences.
func endGold(lane, team *int) *EndGold {
	if lane == nil && team == nil {
		return nil
	}
	return &EndGold{Lane: lane, Team: team}
}

// Badge is a positive thing a game shows (docs/players.md, Stats views —
// badges): deathless (value: the deaths, 0), pentakill (how many),
// perfectGame, objectiveSteal (how many), firstBlood. A typed scoreboard
// knows deaths only.
type Badge struct {
	Key   string  `json:"key"`
	Value float64 `json:"value"`
}

// badges reads a game's badges from its deaths, kills and assists and the
// details' values (nil without details).
func badges(deaths, kills, assists int, values map[string]float64) []Badge {
	out := []Badge{}
	if deaths == 0 && kills+assists > 0 {
		out = append(out, Badge{Key: "deathless", Value: 0})
	}
	for _, b := range []struct{ key, stat string }{
		{"pentakill", "pentaKills"}, {"perfectGame", "perfectGames"}, {"objectiveSteal", "steals"}, {"firstBlood", "firstBlood"},
	} {
		if v := values[b.stat]; v > 0 {
			out = append(out, Badge{Key: b.key, Value: v})
		}
	}
	return out
}

// GameSeries places a championship game: its series, number and opponent.
type GameSeries struct {
	ID       int64      `json:"id"`
	Game     int        `json:"game"`
	Opponent cards.Team `json:"opponent"`
	// StandIn is the team the player filled in for, off its roster, in this
	// game (2026-12-13); nil for a game with their own team.
	StandIn *cards.Team `json:"standIn,omitempty"`
}

// GameLane is a game's lane differences at 10 and 15 minutes, from its
// timeline.
type GameLane struct {
	GoldDiff10 *int `json:"goldDiff10"`
	CSDiff10   *int `json:"csDiff10"`
	XPDiff10   *int `json:"xpDiff10"`
	GoldDiff15 *int `json:"goldDiff15"`
	CSDiff15   *int `json:"csDiff15"`
	XPDiff15   *int `json:"xpDiff15"`
}

// lane returns a timeline's lane differences; nil without a timeline.
func lane(t *Timeline) *GameLane {
	if t == nil {
		return nil
	}
	l := &GameLane{}
	at := func(i int) *LaneDiff {
		if i < len(t.Lane) {
			return t.Lane[i]
		}
		return nil
	}
	if d := at(0); d != nil {
		l.GoldDiff10, l.CSDiff10, l.XPDiff10 = &d.Gold, &d.CS, &d.XP
	}
	if d := at(1); d != nil {
		l.GoldDiff15, l.CSDiff15, l.XPDiff15 = &d.Gold, &d.CS, &d.XP
	}
	return l
}

// ErrInvalidOffset means a game list offset under 0.
var ErrInvalidOffset = errors.New("stats: invalid offset")

// ErrInvalidLimit means a game list limit outside 1 to MaxGames.
var ErrInvalidLimit = errors.New("stats: invalid limit")

// BuildGames returns a player's latest games in view, newest first: ranked,
// their usable solo and flex games; league, this season's championship
// games at any position. With a role, only the games at it, when the view
// offers it (ErrTooFewRoleGames otherwise). With a champion ID, only that
// champion's games at the position its details are measured at, when the
// details' champion filter offers it in view and role
// (ErrTooFewChampionGames otherwise). Like the details, it first derives
// the player's games not derived yet, for at most detailsSyncTime.
func BuildGames(ctx context.Context, db *sql.DB, playerID int64, view View, limit, offset int, role league.Position, champion string) (GameList, error) {
	if limit < 1 || limit > MaxGames {
		return GameList{}, ErrInvalidLimit
	}
	if offset < 0 {
		return GameList{}, ErrInvalidOffset
	}
	out := GameList{View: view, Games: []GameRow{}, Offset: offset}
	var (
		puuid string
		f     filter
		err   error
	)
	if champion == "" && role == "" {
		puuid, err = syncPlayer(ctx, db, playerID)
	} else {
		var (
			v      viewGames
			chosen *offer
		)
		if v, err = loadView(ctx, db, playerID, view, role); err == nil && champion != "" {
			chosen, err = pick(champions(v.counted(), view.minChampionGames()), champion)
		}
		puuid, f = v.puuid, v.filter(chosen)
	}
	if err != nil {
		return GameList{}, err
	}
	switch view {
	case Ranked:
		if puuid == "" {
			return out, nil // no Riot account: no ranked game
		}
		if out.Total, err = rankedTotal(ctx, db, puuid, f); err == nil {
			out.Games, err = rankedRows(ctx, db, puuid, f, limit, offset)
		}
	case League:
		seasonID, seasonErr := league.CurrentSeasonID(ctx, db)
		if errors.Is(seasonErr, league.ErrNoSeason) {
			return out, nil
		}
		if seasonErr != nil {
			return GameList{}, seasonErr
		}
		if out.Total, err = leagueTotal(ctx, db, seasonID, playerID, f); err == nil {
			out.Games, err = leagueRows(ctx, db, seasonID, playerID, f, limit, offset)
		}
	}
	if err != nil {
		return GameList{}, err
	}
	return out, nil
}

// rankedTotal counts an account's usable solo and flex games that f keeps.
func rankedTotal(ctx context.Context, db *sql.DB, puuid string, f filter) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM card_games cg
		WHERE cg.puuid = ? AND cg.usable = 1 AND cg.queue_id IN (?, ?)`+f.where("cg"),
		slices.Concat([]any{puuid, riot.QueueRankedSolo, riot.QueueRankedFlex}, f.args())...).Scan(&n)
	return n, err
}

// rankedRows returns an account's latest usable solo and flex games that
// f keeps, limit of them from offset.
func rankedRows(ctx context.Context, db *sql.DB, puuid string, f filter, limit, offset int) ([]GameRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT cg.match_id, cg.queue_id, rm.game_start, rm.game_duration, COALESCE(cg.position, ''),
			cg.champion_id, cg.champion_name, cg.win, cg.kills, cg.deaths, cg.assists, cg.cs,
			cg.kill_participation, cg.damage_share, cg.cs_at_10, d.stats, t.data
		FROM card_games cg
		JOIN riot_matches rm ON rm.match_id = cg.match_id`+gameJoins+`
		WHERE cg.puuid = ? AND cg.usable = 1 AND cg.queue_id IN (?, ?)`+f.where("cg")+`
		ORDER BY rm.game_start DESC, cg.match_id DESC
		LIMIT ? OFFSET ?`, slices.Concat([]any{puuid, riot.QueueRankedSolo, riot.QueueRankedFlex}, f.args(), []any{limit, offset})...)
	if err != nil {
		return nil, fmt.Errorf("load ranked games: %w", err)
	}
	defer rows.Close()
	out := []GameRow{}
	for rows.Next() {
		var (
			r                     GameRow
			matchID, position     string
			queueID, championID   int
			championName          string
			kp, share, csAt10     sql.NullFloat64
			details, timelineJSON sql.NullString
		)
		if err := rows.Scan(&matchID, &queueID, &r.PlayedAt, &r.Duration, &position, &championID, &championName,
			&r.Win, &r.Kills, &r.Deaths, &r.Assists, &r.CS, &kp, &share, &csAt10, &details, &timelineJSON); err != nil {
			return nil, err
		}
		r.MatchID, r.Source, r.Queue = &matchID, "riot", "solo"
		if queueID == riot.QueueRankedFlex {
			r.Queue = "flex"
		}
		if position != "" {
			r.Position = &position
		}
		r.Champion = cards.ChampionOf(championID, championName)
		r.KillParticipation, r.DamageShare = percentOf(kp), percentOf(share)
		if csAt10.Valid { // Riot's jungle part is a float
			r.CSAt10 = ptr(round(csAt10.Float64, 2))
		}
		values, t, err := decodeGame(details, timelineJSON)
		if err != nil {
			return nil, err
		}
		r.Gold, r.Damage, r.VisionScore = intOf(values, "gold"), intOf(values, "damage"), intOf(values, "visionScore")
		r.Timeline = lane(t)
		r.Badges = badges(r.Deaths, r.Kills, r.Assists, values)
		r.EndGold = endGold(intOf(values, "laneGoldDiff"), intOf(values, "teamGoldDiff"))
		out = append(out, r)
	}
	return out, rows.Err()
}

// leagueTotal counts a player's counting championship games this season
// that f keeps.
func leagueTotal(ctx context.Context, db *sql.DB, seasonID, playerID int64, f filter) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM series_game_players sgp`+leagueJoins+`
		WHERE st.season_id = ? AND sgp.player_id = ?`+leagueCounts+f.where("sgp"),
		slices.Concat([]any{seasonID, playerID}, f.args())...).Scan(&n)
	return n, err
}

// leagueRows returns a player's latest counting championship games this
// season that f keeps, limit of them from offset.
func leagueRows(ctx context.Context, db *sql.DB, seasonID, playerID int64, f filter, limit, offset int) ([]GameRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT g.match_id, se.id, g.number, g.played_at, g.duration, sgp.position, sgp.champion_id,
			g.winner_team_id = sgp.team_id, sgp.kills, sgp.deaths, sgp.assists, sgp.cs, sgp.gold, sgp.damage,
			sgp.vision_score, sgp.kill_participation, sgp.damage_share, cg.cs_at_10, COALESCE(cg.champion_name, ''),
			d.stats, t.data, o.id, o.tag, o.name, o.color, sgp.stand_in, tm.id, tm.tag, tm.name, tm.color,
			(SELECT sgp.gold - l.gold FROM series_game_players l
			 WHERE l.game_id = g.id AND l.position = sgp.position AND l.team_id <> sgp.team_id),
			(SELECT SUM(CASE WHEN x.team_id = sgp.team_id THEN x.gold ELSE -x.gold END) FROM series_game_players x
			 WHERE x.game_id = g.id)
		FROM series_game_players sgp`+leagueJoins+`
		JOIN teams o ON o.id = CASE WHEN se.team_a_id = sgp.team_id THEN se.team_b_id ELSE se.team_a_id END
		JOIN teams tm ON tm.id = sgp.team_id
		LEFT JOIN card_games cg ON cg.match_id = g.match_id AND cg.puuid = sgp.puuid AND cg.usable = 1`+gameJoins+`
		WHERE st.season_id = ? AND sgp.player_id = ?`+leagueCounts+f.where("sgp")+`
		ORDER BY g.played_at DESC, g.id DESC
		LIMIT ? OFFSET ?`, slices.Concat([]any{seasonID, playerID}, f.args(), []any{limit, offset})...)
	if err != nil {
		return nil, fmt.Errorf("load championship games: %w", err)
	}
	defer rows.Close()
	out := []GameRow{}
	for rows.Next() {
		var (
			r                      GameRow
			matchID                sql.NullString
			series                 GameSeries
			position, championName string
			championID             int
			gold, damage, vis      int
			kp, share, csAt10      sql.NullFloat64
			details, timelineJSON  sql.NullString
			laneGold, teamGold     sql.NullInt64
			standIn                bool
			played                 cards.Team
		)
		o := &series.Opponent
		if err := rows.Scan(&matchID, &series.ID, &series.Game, &r.PlayedAt, &r.Duration, &position, &championID,
			&r.Win, &r.Kills, &r.Deaths, &r.Assists, &r.CS, &gold, &damage, &vis, &kp, &share, &csAt10,
			&championName, &details, &timelineJSON, &o.ID, &o.Tag, &o.Name, &o.Color,
			&standIn, &played.ID, &played.Tag, &played.Name, &played.Color, &laneGold, &teamGold); err != nil {
			return nil, err
		}
		if o.TextColor, err = league.TagTextColor(o.Color); err != nil {
			return nil, err
		}
		if standIn {
			if played.TextColor, err = league.TagTextColor(played.Color); err != nil {
				return nil, err
			}
			series.StandIn = &played
		}
		r.Source, r.Queue, r.Series, r.Position = "manual", "league", &series, &position
		if matchID.Valid {
			r.MatchID, r.Source = &matchID.String, "riot"
		}
		// An attached game's match names a champion newer than the table.
		r.Champion = cards.ChampionOf(championID, championName)
		r.Gold, r.Damage, r.VisionScore = &gold, &damage, &vis
		r.KillParticipation, r.DamageShare = percentOf(kp), percentOf(share)
		if csAt10.Valid {
			r.CSAt10 = ptr(round(csAt10.Float64, 2))
		}
		values, t, err := decodeGame(details, timelineJSON)
		if err != nil {
			return nil, err
		}
		r.Timeline = lane(t)
		r.Badges = badges(r.Deaths, r.Kills, r.Assists, values)
		// The typed lines know both sides' gold; a Riot game's detail agrees.
		r.EndGold = endGold(nullInt(laneGold), nullInt(teamGold))
		out = append(out, r)
	}
	return out, rows.Err()
}

// leagueJoins joins a series_game_players sgp line to its game g, series se
// and stage st.
const leagueJoins = `
		JOIN series_games g ON g.id = sgp.game_id
		JOIN series se ON se.id = g.series_id
		JOIN stages st ON st.id = se.stage_id`

// leagueCounts keeps the lines that count: their series has a played
// result, not a walkover, with at least that many games
// (docs/riot_data.md, Championship view).
const leagueCounts = `
		  AND se.score_a IS NOT NULL AND se.walkover = 0 AND g.number <= se.score_a + se.score_b`

// filter is what a game query keeps: one championId (nil: every champion)
// at one position ("": every position).
type filter struct {
	champion *int
	position string
}

// where keeps the rows of table t (with champion_id and position) that f
// keeps; its arguments are f.args().
func (f filter) where(t string) string {
	return `
		  AND (? IS NULL OR ` + t + `.champion_id = ?) AND (? = '' OR ` + t + `.position = ?)`
}

func (f filter) args() []any { return []any{f.champion, f.champion, f.position, f.position} }

// leagueGames returns every counting championship line of the season,
// every player's at every position: an attached Riot game reads its
// card_games, card_game_details and card_timelines rows once derived; a
// typed scoreboard gives the scoreboard stats only.
func leagueGames(ctx context.Context, db *sql.DB, seasonID int64) ([]game, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT sgp.player_id, sgp.position, sgp.champion_id, COALESCE(cg.champion_name, ''),
			g.winner_team_id = sgp.team_id, g.played_at, g.duration, sgp.kills,
			sgp.deaths, sgp.assists, sgp.cs, sgp.gold, sgp.damage, sgp.vision_score, sgp.kill_participation,
			sgp.damage_share, cg.match_id IS NOT NULL, `+gameColumns+`
		FROM series_game_players sgp`+leagueJoins+`
		LEFT JOIN card_games cg ON cg.match_id = g.match_id AND cg.puuid = sgp.puuid AND cg.usable = 1`+gameJoins+`
		WHERE st.season_id = ?`+leagueCounts, seasonID)
	if err != nil {
		return nil, fmt.Errorf("load championship lines: %w", err)
	}
	defer rows.Close()
	var out []game
	for rows.Next() {
		var (
			l          scoreboard
			position   league.Position
			key        int
			name       string
			win, riotG bool
			start      string
		)
		g, err := scanGame(rows, &l.player, &position, &key, &name, &win, &start, &l.duration, &l.kills, &l.deaths,
			&l.assists, &l.cs, &l.gold, &l.damage, &l.vision, &l.killParticipation, &l.damageShare, &riotG)
		if err != nil {
			return nil, err
		}
		if !riotG {
			g = l.game()
		}
		// An attached game's match names a champion newer than the table.
		g.player, g.position, g.champion, g.championKey = l.player, position, cards.ChampionOf(key, name), key
		g.win, g.start = win, start
		out = append(out, g)
	}
	return out, rows.Err()
}

// scoreboard is a series_game_players line as typed.
type scoreboard struct {
	player                                           int64
	duration                                         int // seconds
	kills, deaths, assists, cs, gold, damage, vision int
	killParticipation, damageShare                   sql.NullFloat64
}

// game returns the scoreboard stats of a typed line, per minute over the
// game's duration; everything else is unknown.
func (l scoreboard) game() game {
	minutes := float64(l.duration) / 60
	g := game{minutes: minutes, values: map[string]float64{
		"kills": float64(l.kills), "deaths": float64(l.deaths), "assists": float64(l.assists),
		"damage": float64(l.damage), "gold": float64(l.gold), "visionScore": float64(l.vision),
		"takedownsPerMin": float64(l.kills+l.assists) / minutes,
		"damagePerMin":    float64(l.damage) / minutes,
		"deathsPerMin":    float64(l.deaths) / minutes,
		"csPerMin":        float64(l.cs) / minutes,
		"goldPerMin":      float64(l.gold) / minutes,
		"visionPerMin":    float64(l.vision) / minutes,
	}}
	if l.killParticipation.Valid {
		g.values["killParticipation"] = l.killParticipation.Float64
	}
	if l.damageShare.Valid {
		g.values["damageShare"] = l.damageShare.Float64
	}
	return g
}

// decodeGame decodes a game's details and timeline JSON, either NULL.
func decodeGame(details, timeline sql.NullString) (map[string]float64, *Timeline, error) {
	values := map[string]float64{}
	if details.Valid {
		if err := json.Unmarshal([]byte(details.String), &values); err != nil {
			return nil, nil, fmt.Errorf("decode game details: %w", err)
		}
	}
	if !timeline.Valid {
		return values, nil, nil
	}
	var t Timeline
	if err := json.Unmarshal([]byte(timeline.String), &t); err != nil {
		return nil, nil, fmt.Errorf("decode timeline: %w", err)
	}
	return values, &t, nil
}

// nullInt is a pointer to a NULL-able integer, nil when NULL.
func nullInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

// percentOf turns a fraction into a percentage with one decimal.
func percentOf(f sql.NullFloat64) *float64 {
	if !f.Valid {
		return nil
	}
	return ptr(round(100*f.Float64, 1))
}

func intOf(values map[string]float64, key string) *int {
	v, ok := values[key]
	if !ok {
		return nil
	}
	return ptr(int(v))
}
