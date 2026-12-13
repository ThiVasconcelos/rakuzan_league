package league

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Championship games (docs/league_rules.md, Championship games): a series'
// games and who played them — a scoreboard an admin types from the
// post-game screen, or a Riot match attached by ID. They feed the player
// cards' championship view only: a game never changes the series result.

// Refusals of the game writes; the API answers each with its own code.
var (
	ErrInvalidGameNumber = errors.New("league: game number outside the series' best-of")
	ErrInvalidScoreboard = errors.New("league: invalid scoreboard")
	ErrGameNotFound      = errors.New("league: game not found")
	ErrSeriesNotPlayed   = errors.New("league: series has no played result")
	ErrGameOutOfRange    = errors.New("league: game number beyond the games played")
	ErrWinnerMismatch    = errors.New("league: more game wins than the series score")
	ErrMatchAttached     = errors.New("league: match attached to another game")
	ErrRosterMismatch    = errors.New("league: match players are not the two rosters")
	ErrPlayerNotOnRoster = errors.New("league: player not on the team's roster")
)

// A game lasts 10 to 90 minutes.
const (
	GameMinDuration = 10 * 60 // seconds
	GameMaxDuration = 90 * 60
)

// TeamLines is how many players a team fields in a game: one per lane.
const TeamLines = 5

// lanePositions are the positions a game line takes, in roster order.
var lanePositions = Positions[:TeamLines]

// SeriesGame is one championship game of a series. MatchID is empty for a
// typed scoreboard.
type SeriesGame struct {
	Number       int
	MatchID      string
	BlueTeamID   int64
	WinnerTeamID int64
	Duration     int    // seconds
	PlayedAt     string // RFC 3339 UTC
	Lines        []GameLine
}

// GameLine is one player's line of a game. KillParticipation and
// DamageShare are fractions of the team's totals, nil when the team total
// is 0. PUUID is the account that played an attached Riot game.
type GameLine struct {
	PlayerID          int64
	Nickname          string // read only
	TeamID            int64
	Position          Position
	ChampionID        int
	PUUID             string
	Kills             int
	Deaths            int
	Assists           int
	CS                int
	Gold              int
	Damage            int // to champions
	VisionScore       int
	KillParticipation *float64
	DamageShare       *float64
	// StandIn: a registered player off the team's roster who filled in
	// for this game ("complete", 2026-12-13); the roster does not change.
	StandIn bool
}

// Scoreboard is a game as an admin types it. A zero PlayedAt takes the
// series' agreed time, else now. The lines' shares are computed.
type Scoreboard struct {
	BlueTeamID   int64
	WinnerTeamID int64
	Duration     int
	PlayedAt     time.Time
	Lines        []GameLine
}

// MatchGame is a Riot match read for attaching: each line's PUUID and side
// (Blue) are mapped to the series' rosters, its TeamID (the match's own
// team id until then) to the league team; an empty Position takes the
// player's roster lane.
type MatchGame struct {
	MatchID        string
	QueueID        int    // 0: a custom or tournament-code game
	TournamentCode string // the code a tournament-code game was played with
	Duration       int
	PlayedAt       time.Time
	BlueWon        bool
	Lines          []MatchLine
}

type MatchLine struct {
	GameLine
	Blue bool
}

// Games returns the series' games by number.
func Games(ctx context.Context, db *sql.DB, seriesID int64) ([]SeriesGame, error) {
	if _, err := locate(ctx, db, seriesID); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT g.number, COALESCE(g.match_id, ''), g.blue_team_id, g.winner_team_id, g.duration, g.played_at,
		       l.player_id, p.nickname, l.team_id, l.position, l.champion_id, COALESCE(l.puuid, ''),
		       l.kills, l.deaths, l.assists, l.cs, l.gold, l.damage, l.vision_score, l.kill_participation, l.damage_share,
		       l.stand_in
		FROM series_games g
		JOIN series_game_players l ON l.game_id = g.id
		JOIN players p ON p.id = l.player_id
		WHERE g.series_id = ?
		ORDER BY g.number`, seriesID)
	if err != nil {
		return nil, fmt.Errorf("load series games: %w", err)
	}
	defer rows.Close()
	out := []SeriesGame{}
	for rows.Next() {
		var (
			g        SeriesGame
			l        GameLine
			kp, dmg  sql.NullFloat64
			position string
		)
		if err := rows.Scan(&g.Number, &g.MatchID, &g.BlueTeamID, &g.WinnerTeamID, &g.Duration, &g.PlayedAt,
			&l.PlayerID, &l.Nickname, &l.TeamID, &position, &l.ChampionID, &l.PUUID,
			&l.Kills, &l.Deaths, &l.Assists, &l.CS, &l.Gold, &l.Damage, &l.VisionScore, &kp, &dmg, &l.StandIn); err != nil {
			return nil, err
		}
		l.Position = Position(position)
		if kp.Valid {
			l.KillParticipation = &kp.Float64
		}
		if dmg.Valid {
			l.DamageShare = &dmg.Float64
		}
		if len(out) == 0 || out[len(out)-1].Number != g.Number {
			out = append(out, g)
		}
		last := &out[len(out)-1]
		last.Lines = append(last.Lines, l)
	}
	for i := range out {
		sortLines(out[i])
	}
	return out, rows.Err()
}

// sortLines orders a game's lines blue side first, then by lane.
func sortLines(g SeriesGame) {
	slices.SortFunc(g.Lines, func(a, b GameLine) int {
		return cmp.Or(cmp.Compare(lineSide(g, a), lineSide(g, b)), cmp.Compare(positionOrder(a.Position), positionOrder(b.Position)))
	})
}

func lineSide(g SeriesGame, l GameLine) int {
	if l.TeamID == g.BlueTeamID {
		return 0
	}
	return 1
}

// CheckGameSlot checks that game number of the series can take a game: the
// number within the best-of, the sides decided, a played result (not a
// walkover) with at least that many games.
func CheckGameSlot(ctx context.Context, db *sql.DB, seriesID int64, number int) error {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return err
	}
	return l.gameSlot(number)
}

func (l located) gameSlot(number int) error {
	if number < 1 || number > l.stage.BestOf {
		return ErrInvalidGameNumber
	}
	if _, _, err := l.sides(); err != nil {
		return err
	}
	r := l.series.Result
	if r == nil || r.Walkover {
		return ErrSeriesNotPlayed
	}
	if number > r.ScoreA+r.ScoreB {
		return ErrGameOutOfRange
	}
	return nil
}

// SaveScoreboard records game number of the series as typed, replacing the
// game of that number, an attached match included.
func SaveScoreboard(ctx context.Context, db *sql.DB, seriesID int64, number int, sb Scoreboard, now time.Time) (SeriesGame, error) {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return SeriesGame{}, err
	}
	if err := l.gameSlot(number); err != nil {
		return SeriesGame{}, err
	}
	if err := l.checkScoreboard(sb); err != nil {
		return SeriesGame{}, err
	}
	g := SeriesGame{Number: number, BlueTeamID: sb.BlueTeamID, WinnerTeamID: sb.WinnerTeamID,
		Duration: sb.Duration, PlayedAt: Instant(l.playedAt(sb.PlayedAt, now)), Lines: slices.Clone(sb.Lines)}
	for i := range g.Lines { // typed lines carry no share
		g.Lines[i].KillParticipation, g.Lines[i].DamageShare = nil, nil
	}
	SetShares(g.Lines)
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		if err := onRosters(ctx, tx, g.Lines); err != nil {
			return err
		}
		return l.writeGame(ctx, tx, g)
	})
	if err != nil {
		return SeriesGame{}, err
	}
	return l.game(ctx, db, number)
}

// AttachMatch records game number of the series from a Riot match,
// replacing the game of that number: each of the ten accounts must be an
// approved roster player of the series' teams, five per side. store writes
// the match itself in the same transaction.
func AttachMatch(ctx context.Context, db *sql.DB, seriesID int64, number int, m MatchGame,
	store func(*sql.Tx) error) (SeriesGame, error) {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return SeriesGame{}, err
	}
	if err := l.gameSlot(number); err != nil {
		return SeriesGame{}, err
	}
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		var holder struct {
			series int64
			number int
		}
		err := tx.QueryRowContext(ctx, `SELECT series_id, number FROM series_games WHERE match_id = ?`, m.MatchID).
			Scan(&holder.series, &holder.number)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case holder.series != seriesID || holder.number != number:
			return ErrMatchAttached
		}
		g, err := l.mapMatch(ctx, tx, number, m)
		if err != nil {
			return err
		}
		if err := store(tx); err != nil {
			return err
		}
		return l.writeGame(ctx, tx, g)
	})
	if err != nil {
		return SeriesGame{}, err
	}
	return l.game(ctx, db, number)
}

// DeleteGame removes game number of the series.
func DeleteGame(ctx context.Context, db *sql.DB, seriesID int64, number int) error {
	l, err := locate(ctx, db, seriesID)
	if err != nil {
		return err
	}
	if number < 1 || number > l.stage.BestOf {
		return ErrInvalidGameNumber
	}
	res, err := db.ExecContext(ctx, `DELETE FROM series_games WHERE series_id = ? AND number = ?`, seriesID, number)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return cmp.Or(err, ErrGameNotFound)
	}
	return nil
}

// playedAt is the instant a game is stored with: the one given, else the
// series' agreed time, else now.
func (l located) playedAt(at, now time.Time) time.Time {
	switch {
	case !at.IsZero():
		return at
	case !l.series.ScheduledAt.IsZero():
		return l.series.ScheduledAt
	}
	return now
}

// checkScoreboard checks a typed game: both teams the series', a duration
// of 10 to 90 minutes, ten lines, five per team with each lane once, no
// player or champion twice, no negative count, and no player with more
// takedowns than their team's kills.
func (l located) checkScoreboard(sb Scoreboard) error {
	a, b, err := l.sides()
	if err != nil {
		return err
	}
	inSeries := func(team int64) bool { return team == a || team == b }
	if !inSeries(sb.BlueTeamID) || !inSeries(sb.WinnerTeamID) ||
		sb.Duration < GameMinDuration || sb.Duration > GameMaxDuration || len(sb.Lines) != 2*TeamLines {
		return ErrInvalidScoreboard
	}
	type slot struct {
		team     int64
		position Position
	}
	slots, players, champions := map[slot]bool{}, map[int64]bool{}, map[int]bool{}
	kills := map[int64]int{}
	for _, ln := range sb.Lines {
		s := slot{ln.TeamID, ln.Position}
		if !inSeries(ln.TeamID) || !slices.Contains(lanePositions, ln.Position) || slots[s] ||
			players[ln.PlayerID] || ln.PlayerID <= 0 || ln.ChampionID <= 0 || champions[ln.ChampionID] ||
			min(ln.Kills, ln.Deaths, ln.Assists, ln.CS, ln.Gold, ln.Damage, ln.VisionScore) < 0 {
			return ErrInvalidScoreboard
		}
		slots[s], players[ln.PlayerID], champions[ln.ChampionID] = true, true, true
		kills[ln.TeamID] += ln.Kills
	}
	for _, ln := range sb.Lines {
		if ln.Kills+ln.Assists > kills[ln.TeamID] {
			return ErrInvalidScoreboard
		}
	}
	return nil // ten distinct slots over two teams and five lanes: five per team
}

// SetShares computes each line's kill participation and damage share
// missing (all of a typed scoreboard's) from its team's totals.
func SetShares(lines []GameLine) {
	kills, damage := map[int64]int{}, map[int64]int{}
	for _, ln := range lines {
		kills[ln.TeamID] += ln.Kills
		damage[ln.TeamID] += ln.Damage
	}
	for i := range lines {
		ln := &lines[i]
		ln.KillParticipation = cmp.Or(ln.KillParticipation, share(ln.Kills+ln.Assists, kills[ln.TeamID]))
		ln.DamageShare = cmp.Or(ln.DamageShare, share(ln.Damage, damage[ln.TeamID]))
	}
}

func share(n, of int) *float64 {
	if of == 0 {
		return nil
	}
	v := float64(n) / float64(of)
	return &v
}

// onRosters checks that every line's player holds an approved entry on the
// line's team, a substitute's included — or is a stand-in (2026-12-13): a
// registered player off both teams' rosters, marked so by an admin; never
// one of the other team's players. A line on its team's roster is never a
// stand-in, whatever it says. The peak-elo limit is the admin's to judge.
func onRosters(ctx context.Context, tx *sql.Tx, lines []GameLine) error {
	onTeam := func(team, player int64) (bool, error) {
		var ok bool
		err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM roster_entries WHERE team_id = ? AND player_id = ? AND status = 'approved')`,
			team, player).Scan(&ok)
		return ok, err
	}
	for i := range lines {
		ln := &lines[i]
		ok, err := onTeam(ln.TeamID, ln.PlayerID)
		if err != nil {
			return err
		}
		if ok {
			ln.StandIn = false
			continue
		}
		if !ln.StandIn {
			return ErrPlayerNotOnRoster
		}
		for _, other := range lines {
			if other.TeamID == ln.TeamID {
				continue
			}
			if theirs, err := onTeam(other.TeamID, ln.PlayerID); err != nil {
				return err
			} else if theirs {
				return ErrPlayerNotOnRoster
			}
			break
		}
	}
	return nil
}

// mapMatch maps a match's ten accounts to the approved roster players of
// the series' teams, every blue account on one team and every red account
// on the other.
func (l located) mapMatch(ctx context.Context, tx *sql.Tx, number int, m MatchGame) (SeriesGame, error) {
	a, b, err := l.sides()
	if err != nil {
		return SeriesGame{}, err
	}
	g := SeriesGame{Number: number, MatchID: m.MatchID, Duration: m.Duration, PlayedAt: Instant(m.PlayedAt)}
	if len(m.Lines) != 2*TeamLines {
		return SeriesGame{}, ErrRosterMismatch
	}
	sides := map[bool]int64{} // blue → team
	taken := map[int64]map[Position]bool{a: {}, b: {}}
	for _, ml := range m.Lines {
		ln := ml.GameLine
		var roster string
		err := tx.QueryRowContext(ctx, `
			SELECT p.id, r.team_id, COALESCE(r.position, '') FROM players p
			JOIN roster_entries r ON r.player_id = p.id AND r.status = 'approved'
			WHERE p.puuid = ? AND r.team_id IN (?, ?)`, ln.PUUID, a, b).Scan(&ln.PlayerID, &ln.TeamID, &roster)
		if errors.Is(err, sql.ErrNoRows) {
			return SeriesGame{}, ErrRosterMismatch
		}
		if err != nil {
			return SeriesGame{}, err
		}
		if team, ok := sides[ml.Blue]; ok && team != ln.TeamID {
			return SeriesGame{}, ErrRosterMismatch
		}
		sides[ml.Blue] = ln.TeamID
		if ln.Position == "" {
			ln.Position = Position(roster)
		}
		if !slices.Contains(lanePositions, ln.Position) || taken[ln.TeamID][ln.Position] {
			return SeriesGame{}, ErrRosterMismatch
		}
		taken[ln.TeamID][ln.Position] = true
		g.Lines = append(g.Lines, ln)
	}
	if sides[true] == sides[false] {
		return SeriesGame{}, ErrRosterMismatch
	}
	g.BlueTeamID, g.WinnerTeamID = sides[true], sides[m.BlueWon]
	SetShares(g.Lines)
	return g, nil
}

// writeGame replaces game g.Number of the series, refusing more game wins
// than a team's series score. Only the games the result counts are
// counted: one stored beyond them (left by a correction to fewer games) is
// ignored, as the cards ignore it.
func (l located) writeGame(ctx context.Context, tx *sql.Tx, g SeriesGame) error {
	r := l.series.Result // gameSlot checked it
	rows, err := tx.QueryContext(ctx, `
		SELECT winner_team_id FROM series_games WHERE series_id = ? AND number <> ? AND number <= ?`,
		l.series.ID, g.Number, r.ScoreA+r.ScoreB)
	if err != nil {
		return err
	}
	wins := map[int64]int{g.WinnerTeamID: 1}
	for rows.Next() {
		var team int64
		if err := rows.Scan(&team); err != nil {
			rows.Close()
			return err
		}
		wins[team]++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if wins[l.series.TeamA] > r.ScoreA || wins[l.series.TeamB] > r.ScoreB {
		return ErrWinnerMismatch
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM series_games WHERE series_id = ? AND number = ?`, l.series.ID, g.Number); err != nil {
		return err
	}
	var matchID sql.NullString
	if g.MatchID != "" {
		matchID = sql.NullString{String: g.MatchID, Valid: true}
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO series_games (series_id, number, match_id, blue_team_id, winner_team_id, duration, played_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		l.series.ID, g.Number, matchID, g.BlueTeamID, g.WinnerTeamID, g.Duration, g.PlayedAt)
	if err != nil {
		return err
	}
	gameID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for _, ln := range g.Lines {
		var puuid sql.NullString
		if g.MatchID != "" {
			puuid = sql.NullString{String: ln.PUUID, Valid: true}
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO series_game_players (game_id, player_id, team_id, position, champion_id, puuid,
				kills, deaths, assists, cs, gold, damage, vision_score, kill_participation, damage_share, stand_in)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			gameID, ln.PlayerID, ln.TeamID, ln.Position, ln.ChampionID, puuid,
			ln.Kills, ln.Deaths, ln.Assists, ln.CS, ln.Gold, ln.Damage, ln.VisionScore,
			ln.KillParticipation, ln.DamageShare, ln.StandIn); err != nil {
			return err
		}
	}
	return nil
}

// game reads one stored game of the series back.
func (l located) game(ctx context.Context, db *sql.DB, number int) (SeriesGame, error) {
	games, err := Games(ctx, db, l.series.ID)
	if err != nil {
		return SeriesGame{}, err
	}
	i := slices.IndexFunc(games, func(g SeriesGame) bool { return g.Number == number })
	if i < 0 {
		return SeriesGame{}, ErrGameNotFound
	}
	return games[i], nil
}
