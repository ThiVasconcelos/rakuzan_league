package tournament

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// How Riot's word about a code's game becomes a match: a callback opens a
// watch, and Watch, every WatchInterval, asks Riot about each watched code;
// Poll, every collection run, asks about every recent code, covering a
// missed callback. Nothing in a callback is trusted: its body only names a
// code. A lobby can host more than one game — a remake's replay, "play
// again" for the series' next game —, so every game a code played is
// recorded, and each complete one is a game of its own.
const (
	// WatchInterval is how often serve runs Watch. A callback within it
	// of the last one changes nothing, so replayed callbacks cost a
	// lookup.
	WatchInterval = time.Minute
	// watchFor is how long a callback keeps its code watched: Riot's
	// match data can lag the end of the game.
	watchFor = 20 * time.Minute
	// pollFor is how long after its creation Poll keeps asking about a
	// code: a series is played within its stage week, or postponed once.
	pollFor = 30 * 24 * time.Hour
	// maxCodeLength bounds a callback's code before any lookup; Riot's are
	// about 40 characters.
	maxCodeLength = 128
)

// Callback takes Riot's report that a code's game ended. It opens a watch
// on a stored code, or restarts it unless the last callback came within
// WatchInterval, and reports whether the code is stored; it asks Riot
// nothing. A code with an attached game is watched too: its lobby may
// play the series' next game.
func (s *Service) Callback(ctx context.Context, code string) (known bool, err error) {
	if code == "" || len(code) > maxCodeLength {
		return false, nil
	}
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM tournament_codes WHERE code = ?)`, code).Scan(&known)
	if err != nil || !known {
		return false, err
	}
	now := s.now()
	_, err = s.db.ExecContext(ctx, `
		UPDATE tournament_codes SET callback_at = ?
		WHERE code = ? AND (callback_at IS NULL OR callback_at <= ?)`,
		league.Instant(now), code, league.Instant(now.Add(-WatchInterval)))
	return true, err
}

// Watch asks Riot about every code a callback opened a watch on in the
// last watchFor: what Watch and Poll ask is check's. It returns how many
// games it attached.
func (s *Service) Watch(ctx context.Context) (int, error) {
	return s.checkCodes(ctx, `c.callback_at >= ?`, league.Instant(s.now().Add(-watchFor)))
}

// Poll asks Riot about every code made in the last pollFor, covering a
// missed callback: a pass of each collection run. It returns how many
// games it attached.
func (s *Service) Poll(ctx context.Context) (int, error) {
	return s.checkCodes(ctx, `c.created_at >= ?`, league.Instant(s.now().Add(-pollFor)))
}

// checkCodes checks the current mode's codes matching where, oldest
// first, one pass at a time. Riot's stub plays no game, so in stub mode
// there is nothing to ask. An error about one code is logged and skipped,
// but for a rejected key, the rate limit or an ended context, which stop
// it.
func (s *Service) checkCodes(ctx context.Context, where string, args ...any) (int, error) {
	if s.mode != riot.TournamentReal {
		return 0, nil
	}
	s.checking.Lock()
	defer s.checking.Unlock()
	ctx = riot.Background(ctx)
	codes, err := s.codes(ctx, `c.mode = ? AND `+where, append([]any{s.mode}, args...)...)
	if err != nil {
		return 0, err
	}
	attached := 0
	for _, c := range slices.Backward(codes) {
		n, err := s.check(ctx, c)
		attached += n
		switch {
		case err == nil:
		case ctx.Err() != nil || errors.Is(err, riot.ErrKeyRejected) || errors.Is(err, riot.ErrRateLimited):
			return attached, fmt.Errorf("code %s: %w", c.Code, err)
		default:
			s.log.Warn("tournament code not checked", "code", c.Code, "err", err)
		}
	}
	return attached, nil
}

// detail is a match-v5 detail and the game ingest.ReadMatch read from it.
type detail struct {
	raw  json.RawMessage
	game league.MatchGame
}

// check asks Riot which games the code played, records each new one
// (record), then attaches what the code's games give: series games
// (attachSeries) or the test game's match (attachTest). It returns how
// many games it attached.
func (s *Service) check(ctx context.Context, c Code) (int, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE tournament_codes SET checked_at = ? WHERE code = ?`,
		league.Instant(s.now()), c.Code); err != nil {
		return 0, err
	}
	games, err := s.riot.GamesByCode(ctx, c.Code)
	if errors.Is(err, riot.ErrNotFound) || err == nil && len(games) == 0 {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	recorded := map[string]bool{}
	for _, g := range c.Games {
		recorded[g.MatchID] = true
	}
	read := map[string]detail{} // the complete games' details this check fetched
	slices.SortFunc(games, func(a, b riot.TournamentGame) int { return cmp.Compare(a.GameID, b.GameID) })
	for _, g := range games {
		id, err := ingest.ParseMatchID(strconv.FormatInt(g.GameID, 10))
		if err != nil {
			return 0, fmt.Errorf("game id %d: %w", g.GameID, err)
		}
		if recorded[id] {
			continue
		}
		recorded[id] = true
		d, complete, err := s.record(ctx, c, id)
		if err != nil {
			return 0, err
		}
		if complete {
			read[id] = d
		}
	}
	if c.SeriesID != 0 {
		return s.attachSeries(ctx, c.SeriesID, read)
	}
	return s.attachTest(ctx, c, read)
}

// record fetches the detail of game id of the code and records the game
// if the detail carries the code — Riot's own record, not the callback's
// word: complete or not (a remake, an unfinished game…), and for a series
// code's complete game the team that won it, a suggestion, never the
// series result. Nothing is recorded while Riot's match data lags the
// game. It reports whether it recorded a complete game.
func (s *Service) record(ctx context.Context, c Code, id string) (detail, bool, error) {
	raw, err := s.riot.Match(ctx, id)
	if errors.Is(err, riot.ErrNotFound) {
		return detail{}, false, nil
	}
	if err != nil {
		return detail{}, false, err
	}
	game, err := ingest.ReadMatch(id, raw)
	complete := err == nil
	if !complete && !errors.Is(err, ingest.ErrMatchIncomplete) && !errors.Is(err, ingest.ErrMatchNotRift) {
		return detail{}, false, err
	}
	if !strings.EqualFold(game.TournamentCode, c.Code) {
		s.log.Error("tournament game does not carry its code", "code", c.Code, "match_id", id, "carries", game.TournamentCode)
		return detail{}, false, nil
	}
	var winner int64
	if complete && c.SeriesID != 0 {
		if winner, err = s.winner(ctx, c.SeriesID, game.Lines, game.BlueWon); err != nil {
			return detail{}, false, err
		}
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO tournament_code_games (code, match_id, played_at, complete, winner_team_id)
		VALUES (?, ?, ?, ?, NULLIF(?, 0))`,
		c.Code, id, league.Instant(game.PlayedAt), complete, winner); err != nil {
		return detail{}, false, err
	}
	s.log.Info("tournament game recorded", "code", c.Code, "match_id", id, "complete", complete)
	return detail{raw: raw, game: game}, complete, nil
}

// attachSeries attaches the series' complete code games, oldest first, to
// its games: a code's first game takes the code's game number, and each
// game a number above the one before it — the next game played in a lobby
// is the series' next game. A game is attached once (ingest.AttachDetail:
// the scoreboard comes from the match), into an empty series game or over
// a typed scoreboard, never over another match: an attached match, the
// admin's or an earlier check's, stands. A game the championship refuses
// (no result yet, beyond the games played, another roster…) is retried at
// each check; an admin can attach it by ID to see why. It returns how
// many games it attached.
func (s *Service) attachSeries(ctx context.Context, seriesID int64, read map[string]detail) (int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT g.match_id, c.game_number, g.attached_at IS NOT NULL,
		       COALESCE((SELECT sg.number FROM series_games sg WHERE sg.series_id = c.series_id AND sg.match_id = g.match_id), 0)
		FROM tournament_code_games g JOIN tournament_codes c ON c.code = g.code
		WHERE c.series_id = ? AND c.mode = ? AND g.complete
		ORDER BY g.played_at, g.match_id`, seriesID, s.mode)
	if err != nil {
		return 0, err
	}
	type slot struct {
		matchID string
		number  int
	}
	var todo []slot
	number := 0
	for rows.Next() {
		var (
			id               string
			codeGame, holder int
			attached         bool
		)
		if err := rows.Scan(&id, &codeGame, &attached, &holder); err != nil {
			rows.Close()
			return 0, err
		}
		switch {
		case holder != 0:
			number = holder
		case attached: // moved or removed by an admin since: that stands
			number = max(codeGame, number+1)
		default:
			number = max(codeGame, number+1)
			todo = append(todo, slot{id, number})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	attached := 0
	for _, sl := range todo {
		ok, err := s.attachGame(ctx, seriesID, sl.number, sl.matchID, read)
		if err != nil {
			return attached, err
		}
		if ok {
			attached++
		}
	}
	return attached, nil
}

// attachGame attaches a code's complete game as game number of the series,
// unless the championship refuses it (logged) or that game holds another
// match. It reports whether it attached the game.
func (s *Service) attachGame(ctx context.Context, seriesID int64, number int, matchID string, read map[string]detail) (bool, error) {
	refused := func(err error) (bool, error) {
		s.log.Info("tournament game not attached", "match_id", matchID, "series", seriesID, "game", number, "err", err)
		return false, nil
	}
	// Before any request: the series game must take a game (a played
	// result with enough games) and hold no match.
	if err := league.CheckGameSlot(ctx, s.db, seriesID, number); err != nil {
		return refused(err)
	}
	var held bool
	if err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM series_games WHERE series_id = ? AND number = ? AND match_id IS NOT NULL)`,
		seriesID, number).Scan(&held); err != nil {
		return false, err
	}
	if held {
		return refused(league.ErrMatchAttached)
	}
	d, ok, err := s.detail(ctx, matchID, read)
	if !ok || err != nil {
		return false, err
	}
	if _, err := s.ingest.AttachDetail(ctx, seriesID, number, d.raw, d.game); err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return refused(err)
	}
	if err := s.attached(ctx, matchID); err != nil {
		return true, err
	}
	s.log.Info("tournament game attached", "match_id", matchID, "series", seriesID, "game", number)
	return true, nil
}

// attachTest reads the code's newest complete game into its test game,
// once. It returns how many games it attached: 0 or 1.
func (s *Service) attachTest(ctx context.Context, c Code, read map[string]detail) (int, error) {
	var (
		matchID  string
		attached bool
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT match_id, attached_at IS NOT NULL FROM tournament_code_games
		WHERE code = ? AND complete ORDER BY played_at DESC, match_id DESC LIMIT 1`, c.Code).Scan(&matchID, &attached)
	if errors.Is(err, sql.ErrNoRows) || err == nil && attached {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	d, ok, err := s.detail(ctx, matchID, read)
	if !ok || err != nil {
		return 0, err
	}
	if err := s.storeTestMatch(ctx, c.TestGameID, d.game); err != nil {
		return 0, err
	}
	if err := s.attached(ctx, matchID); err != nil {
		return 1, err
	}
	s.log.Info("tournament game attached", "code", c.Code, "match_id", matchID, "test_game", c.TestGameID)
	return 1, nil
}

// detail returns a recorded complete game's detail: this check's, else
// fetched again; ok is false while Riot does not answer it.
func (s *Service) detail(ctx context.Context, matchID string, read map[string]detail) (detail, bool, error) {
	if d, ok := read[matchID]; ok {
		return d, true, nil
	}
	raw, err := s.riot.Match(ctx, matchID)
	if errors.Is(err, riot.ErrNotFound) {
		return detail{}, false, nil
	}
	if err != nil {
		return detail{}, false, err
	}
	game, err := ingest.ReadMatch(matchID, raw)
	if err != nil {
		return detail{}, false, fmt.Errorf("match %s: %w", matchID, err)
	}
	return detail{raw: raw, game: game}, true, nil
}

// attached marks a code's game attached.
func (s *Service) attached(ctx context.Context, matchID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tournament_code_games SET attached_at = ? WHERE match_id = ?`,
		league.Instant(s.now()), matchID)
	return err
}

// winner returns the team of the series' season holding at least three
// of the winning side's accounts on its approved roster, else 0.
func (s *Service) winner(ctx context.Context, seriesID int64, lines []league.MatchLine, blueWon bool) (int64, error) {
	var puuids []string
	for _, l := range lines {
		if l.Blue == blueWon {
			puuids = append(puuids, l.PUUID)
		}
	}
	list, err := json.Marshal(puuids)
	if err != nil {
		return 0, err
	}
	var team int64
	err = s.db.QueryRowContext(ctx, `
		SELECT r.team_id FROM roster_entries r
		JOIN players p ON p.id = r.player_id
		JOIN teams t ON t.id = r.team_id
		WHERE r.status = 'approved' AND p.puuid IN (SELECT value FROM json_each(?))
		  AND t.season_id = (SELECT st.season_id FROM series s JOIN stages st ON st.id = s.stage_id WHERE s.id = ?)
		GROUP BY r.team_id HAVING COUNT(*) >= 3`, string(list), seriesID).Scan(&team)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return team, err
}
