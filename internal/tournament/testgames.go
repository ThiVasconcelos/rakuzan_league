package tournament

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// Test games (docs/riot_data.md, Tournament codes): a game outside the
// season that an admin names to try the Riot pipeline — a pasted match
// now, a code's game with the real Tournament API. Nothing else reads
// their tables: they never reach the standings, the cards, the Nota
// Rakuzan, the MVP or the tavern.

// maxTestName is the longest test game name, in characters.
const maxTestName = 60

// Entry names one side's participant: a league player, or the Riot ID
// ("Name#TAG") of someone outside the league.
type Entry struct {
	PlayerID int64
	RiotID   string
}

// Participant is a test game side's participant. Linked reports a known
// PUUID: a player's linked account, or a Riot ID resolved for a code.
type Participant struct {
	PlayerID int64  // 0 for a Riot ID
	Nickname string // a player's
	RiotID   string // the Riot ID named, else the player's
	Linked   bool
	puuid    string
}

// TestGame is a test game with its newest code and its match, if any.
// Lines are read by TestGame only.
type TestGame struct {
	ID          int64
	Name        string
	CreatedAt   string
	CreatedByID int64
	CreatedBy   string // the admin's name
	Sides       [2][]Participant
	Code        *Code
	Match       *TestMatch
	Lines       []TestLine
}

// TestMatch is the match a test game's lines come from.
type TestMatch struct {
	MatchID    string
	QueueID    int
	Duration   int // seconds
	BlueWon    bool
	PlayedAt   string
	AttachedAt string
}

// TestLine is a league player's or a side's line, with a championship
// game's columns: PlayerID and Nickname when the account is a league
// player's, RiotID when it is a side's Riot ID; TeamID is the match's.
type TestLine struct {
	league.GameLine
	Blue   bool
	RiotID string
}

// CreateTestGame stores a test game the user names, with up to five
// participants a side, and returns it.
func (s *Service) CreateTestGame(ctx context.Context, userID int64, name string, sides [2][]Entry) (TestGame, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxTestName {
		return TestGame{}, ErrInvalidTestGame
	}
	players, riotIDs := map[int64]bool{}, map[string]bool{}
	for i, side := range sides {
		if len(side) > league.TeamLines {
			return TestGame{}, ErrInvalidTestGame
		}
		for j, e := range side {
			switch {
			case e.PlayerID > 0 && e.RiotID == "" && !players[e.PlayerID]:
				players[e.PlayerID] = true
			case e.PlayerID == 0:
				gameName, tagLine, ok := riot.ParseRiotID(e.RiotID)
				if !ok || riotIDs[riot.IDKey(gameName+"#"+tagLine)] {
					return TestGame{}, ErrInvalidTestGame
				}
				riotIDs[riot.IDKey(gameName+"#"+tagLine)] = true
				sides[i][j].RiotID = gameName + "#" + tagLine
			default:
				return TestGame{}, ErrInvalidTestGame
			}
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TestGame{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO test_games (name, created_by, created_at) VALUES (?, ?, ?)`,
		name, userID, league.Instant(s.now()))
	if err != nil {
		return TestGame{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return TestGame{}, err
	}
	for i, side := range sides {
		for j, e := range side {
			if e.PlayerID > 0 {
				var known bool
				if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM players WHERE id = ?)`, e.PlayerID).
					Scan(&known); err != nil {
					return TestGame{}, err
				}
				if !known {
					return TestGame{}, ErrInvalidTestGame
				}
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO test_game_sides (test_game_id, side, slot, player_id, riot_id)
				VALUES (?, ?, ?, NULLIF(?, 0), NULLIF(?, ''))`, id, i+1, j+1, e.PlayerID, e.RiotID); err != nil {
				return TestGame{}, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return TestGame{}, err
	}
	return s.TestGame(ctx, id)
}

// TestGames returns every test game, newest first, without lines.
func (s *Service) TestGames(ctx context.Context) ([]TestGame, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM test_games ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("load test games: %w", err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]TestGame, 0, len(ids))
	for _, id := range ids {
		g, err := s.testGame(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}

// TestGame returns the test game with its lines.
func (s *Service) TestGame(ctx context.Context, id int64) (TestGame, error) {
	g, err := s.testGame(ctx, id)
	if err != nil {
		return g, err
	}
	g.Lines, err = s.testLines(ctx, id)
	return g, err
}

// testGame reads a test game without its lines.
func (s *Service) testGame(ctx context.Context, id int64) (TestGame, error) {
	g := TestGame{ID: id}
	var (
		m        TestMatch
		blueWon  sql.NullBool
		queue    sql.NullInt64
		duration sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT g.name, g.created_at, g.created_by, u.name, COALESCE(g.match_id, ''), g.queue_id, g.duration, g.blue_won,
		       COALESCE(g.played_at, ''), COALESCE(g.attached_at, '')
		FROM test_games g JOIN users u ON u.id = g.created_by
		WHERE g.id = ?`, id).Scan(&g.Name, &g.CreatedAt, &g.CreatedByID, &g.CreatedBy, &m.MatchID, &queue, &duration,
		&blueWon, &m.PlayedAt, &m.AttachedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return g, ErrTestGameNotFound
	}
	if err != nil {
		return g, err
	}
	if m.MatchID != "" {
		m.QueueID, m.Duration, m.BlueWon = int(queue.Int64), int(duration.Int64), blueWon.Bool
		g.Match = &m
	}
	if g.Sides, err = s.sides(ctx, id); err != nil {
		return g, err
	}
	codes, err := s.codes(ctx, `c.test_game_id = ?`, id)
	if len(codes) > 0 {
		g.Code = &codes[0]
	}
	return g, err
}

// sides returns a test game's two sides; ErrTestGameNotFound for an
// unknown test game.
func (s *Service) sides(ctx context.Context, testGameID int64) ([2][]Participant, error) {
	var sides [2][]Participant
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM test_games WHERE id = ?)`, testGameID).
		Scan(&exists); err != nil {
		return sides, err
	}
	if !exists {
		return sides, ErrTestGameNotFound
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.side, COALESCE(d.player_id, 0), COALESCE(p.nickname, ''),
		       COALESCE(d.riot_id, p.riot_game_name || '#' || p.riot_tag_line, ''), COALESCE(d.puuid, p.puuid, '')
		FROM test_game_sides d LEFT JOIN players p ON p.id = d.player_id
		WHERE d.test_game_id = ?
		ORDER BY d.side, d.slot`, testGameID)
	if err != nil {
		return sides, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			side int
			p    Participant
		)
		if err := rows.Scan(&side, &p.PlayerID, &p.Nickname, &p.RiotID, &p.puuid); err != nil {
			return sides, err
		}
		p.Linked = p.puuid != ""
		sides[side-1] = append(sides[side-1], p)
	}
	return sides, rows.Err()
}

// testLines returns a test game's lines, blue side first, then by lane.
func (s *Service) testLines(ctx context.Context, id int64) ([]TestLine, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.puuid, l.blue, l.position, l.champion_id, l.kills, l.deaths, l.assists, l.cs, l.gold, l.damage,
		       l.vision_score, l.kill_participation, l.damage_share,
		       COALESCE(p.id, 0), COALESCE(p.nickname, ''), COALESCE(d.riot_id, '')
		FROM test_game_lines l
		LEFT JOIN players p ON p.puuid = l.puuid
		LEFT JOIN test_game_sides d ON d.test_game_id = l.test_game_id AND d.puuid = l.puuid AND d.riot_id IS NOT NULL
		WHERE l.test_game_id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TestLine{}
	for rows.Next() {
		var (
			l        TestLine
			position string
			kp, dmg  sql.NullFloat64
		)
		if err := rows.Scan(&l.PUUID, &l.Blue, &position, &l.ChampionID, &l.Kills, &l.Deaths, &l.Assists, &l.CS,
			&l.Gold, &l.Damage, &l.VisionScore, &kp, &dmg, &l.PlayerID, &l.Nickname, &l.RiotID); err != nil {
			return nil, err
		}
		l.Position = league.Position(position)
		if kp.Valid {
			l.KillParticipation = &kp.Float64
		}
		if dmg.Valid {
			l.DamageShare = &dmg.Float64
		}
		out = append(out, l)
	}
	lane := func(p league.Position) int {
		if i := slices.Index(league.Positions, p); i >= 0 {
			return i
		}
		return len(league.Positions)
	}
	slices.SortFunc(out, func(a, b TestLine) int {
		return cmp.Or(-cmp.Compare(boolInt(a.Blue), boolInt(b.Blue)), cmp.Compare(lane(a.Position), lane(b.Position)))
	})
	return out, rows.Err()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// DeleteTestGame removes a test game with its sides, lines and codes.
func (s *Service) DeleteTestGame(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM test_games WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return cmp.Or(err, ErrTestGameNotFound)
	}
	return nil
}

// TestMatch reads a match into the test game, replacing its earlier one:
// any finished game on Summoner's Rift, a normal or ranked one too, read
// as a championship game is (storeTestMatch). It resolves the sides' Riot
// IDs to find their lines, refuses what ingest.ReadMatch refuses, and
// answers ingest.ErrMatchNotFound when Riot has no such match.
func (s *Service) TestMatch(ctx context.Context, testGameID int64, rawID string) (TestGame, error) {
	id, err := ingest.ParseMatchID(rawID)
	if err != nil {
		return TestGame{}, err
	}
	if _, err := s.sides(ctx, testGameID); err != nil {
		return TestGame{}, err
	}
	if s.riot == nil {
		return TestGame{}, ErrNoRiot
	}
	raw, err := s.riot.Match(ctx, id)
	if errors.Is(err, riot.ErrNotFound) {
		return TestGame{}, ingest.ErrMatchNotFound
	}
	if err != nil {
		return TestGame{}, fmt.Errorf("match %s: %w", id, err)
	}
	game, err := ingest.ReadMatch(id, raw)
	if err != nil {
		return TestGame{}, err
	}
	if _, err := s.resolvedSides(ctx, testGameID); err != nil {
		return TestGame{}, err
	}
	if err := s.storeTestMatch(ctx, testGameID, game); err != nil {
		return TestGame{}, err
	}
	return s.TestGame(ctx, testGameID)
}

// storeTestMatch replaces the test game's match and lines with game's.
// Each side's shares are completed from its totals as a championship
// game's are, over the match's team ids. Only the lines of league players
// and of the sides' resolved Riot IDs are kept: anyone else — a stranger
// in a ranked game, a Co-op vs AI bot — counts in the totals only
// (docs/riot_data.md, Riot policy constraints).
func (s *Service) storeTestMatch(ctx context.Context, testGameID int64, game league.MatchGame) error {
	lines := make([]league.GameLine, len(game.Lines))
	for i, l := range game.Lines {
		lines[i] = l.GameLine
	}
	league.SetShares(lines)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM test_game_lines WHERE test_game_id = ?`, testGameID); err != nil {
		return err
	}
	for i, l := range lines {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO test_game_lines (test_game_id, puuid, blue, position, champion_id, kills, deaths, assists,
				cs, gold, damage, vision_score, kill_participation, damage_share)
			SELECT ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14
			WHERE EXISTS (SELECT 1 FROM players WHERE puuid = ?2)
			   OR EXISTS (SELECT 1 FROM test_game_sides WHERE test_game_id = ?1 AND puuid = ?2)`,
			testGameID, l.PUUID, game.Lines[i].Blue, l.Position, l.ChampionID, l.Kills, l.Deaths, l.Assists,
			l.CS, l.Gold, l.Damage, l.VisionScore, l.KillParticipation, l.DamageShare); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE test_games SET match_id = ?, queue_id = ?, duration = ?, blue_won = ?, played_at = ?, attached_at = ?
		WHERE id = ?`,
		game.MatchID, game.QueueID, game.Duration, game.BlueWon, league.Instant(game.PlayedAt), league.Instant(s.now()),
		testGameID); err != nil {
		return err
	}
	return tx.Commit()
}

// LobbyEvent is a lobby event with its player, when known: a league
// player by PUUID, or a test game side's Riot ID.
type LobbyEvent struct {
	At       string // RFC 3339 UTC; empty when Riot's timestamp is unreadable
	Type     string
	PlayerID int64
	Nickname string
	RiotID   string
}

// LobbyEvents returns the events of a code's lobby, oldest first.
func (s *Service) LobbyEvents(ctx context.Context, code string) ([]LobbyEvent, error) {
	if err := s.codesOn(); err != nil {
		return nil, err
	}
	events, err := s.riot.LobbyEvents(ctx, code)
	if err != nil {
		return nil, err
	}
	out := make([]LobbyEvent, 0, len(events))
	for _, e := range events {
		ev := LobbyEvent{Type: e.EventType, At: eventTime(e.Timestamp)}
		if e.PUUID != "" {
			err := s.db.QueryRowContext(ctx, `
				SELECT COALESCE((SELECT id FROM players WHERE puuid = ?1), 0),
				       COALESCE((SELECT nickname FROM players WHERE puuid = ?1), ''),
				       COALESCE((SELECT d.riot_id FROM test_game_sides d
				                 JOIN tournament_codes c ON c.test_game_id = d.test_game_id
				                 WHERE c.code = ?2 AND d.puuid = ?1), '')`, e.PUUID, code).
				Scan(&ev.PlayerID, &ev.Nickname, &ev.RiotID)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, ev)
	}
	return out, nil
}

// javaDate is how Riot's stub writes a lobby event's time (Java's
// Date.toString), seen 2026-12-05: "Sat Dec 05 20:31:06 UTC 2026".
const javaDate = "Mon Jan 02 15:04:05 MST 2006"

// eventTime reads a lobby event's timestamp — epoch milliseconds, or the
// stub's javaDate — as RFC 3339 UTC; empty when it is neither.
func eventTime(s string) string {
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
		return league.Instant(time.UnixMilli(ms))
	}
	if t, err := time.Parse(javaDate, s); err == nil {
		return league.Instant(t)
	}
	return ""
}
