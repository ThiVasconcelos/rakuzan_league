package tournament

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// Code is a stored tournament code: of a series game (SeriesID and Game)
// or of a test game (TestGameID). Empty strings and zeros stand for unset
// columns.
type Code struct {
	Code       string
	Mode       riot.TournamentMode
	SeriesID   int64
	Game       int
	TestGameID int64
	CreatedAt  string
	CallbackAt string     // Riot's latest callback naming it
	CheckedAt  string     // when Riot was last asked about its games
	Games      []CodeGame // the games it played, oldest first
	Superseded bool       // a newer code exists for the same game
}

// CodeGame is a game Riot played with a code, its match-v5 detail checked
// to carry the code. Empty strings and zeros stand for unset columns.
type CodeGame struct {
	MatchID      string
	PlayedAt     string
	Complete     bool   // false: a remake, an unfinished game or one outside 10 to 90 minutes, never attached
	WinnerTeamID int64  // a series code's: a suggestion, never the series result
	AttachedAt   string // it became a series game or the test game's match
	Number       int    // the series game holding the match now
}

// Missing is someone a code cannot let in: a player without a linked
// Riot account, or a Riot ID Riot does not know.
type Missing struct {
	PlayerID int64  // 0 for a Riot ID
	Nickname string // a player's
	RiotID   string // a Riot ID's
	TeamID   int64  // a series player's team
}

// lobby is a code's lobby settings: a tournament draft on Summoner's Rift,
// open to spectators, for the PUUIDs given (anyone with the code when
// none).
func lobby(size int, puuids []string, metadata string) riot.CodeParams {
	return riot.CodeParams{AllowedParticipants: puuids, Metadata: metadata, TeamSize: size,
		PickType: riot.PickTournamentDraft, MapType: riot.MapSummonersRift, SpectatorType: riot.SpectatorAll}
}

// SeriesCode makes a code for game number of the series and stores it for
// the user: a 5v5 lobby open to both teams' approved roster players,
// substitutes included, who have a linked Riot account; missing lists the
// others. An earlier code of the game is kept, unused.
func (s *Service) SeriesCode(ctx context.Context, userID, seriesID int64, number int) (Code, []Missing, error) {
	if err := s.codesOn(); err != nil {
		return Code{}, nil, err
	}
	season, series, err := locateSeries(ctx, s.db, seriesID, number)
	if err != nil {
		return Code{}, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.nickname, COALESCE(p.puuid, ''), r.team_id FROM roster_entries r
		JOIN players p ON p.id = r.player_id
		WHERE r.status = 'approved' AND r.team_id IN (?, ?)
		ORDER BY r.team_id = ? DESC, p.id`, series.TeamA, series.TeamB, series.TeamA)
	if err != nil {
		return Code{}, nil, err
	}
	puuids, missing := []string{}, []Missing{}
	for rows.Next() {
		var (
			m     Missing
			puuid string
		)
		if err := rows.Scan(&m.PlayerID, &m.Nickname, &puuid, &m.TeamID); err != nil {
			rows.Close()
			return Code{}, nil, err
		}
		if puuid == "" {
			missing = append(missing, m)
		} else {
			puuids = append(puuids, puuid)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Code{}, nil, err
	}
	tournament, err := s.tournamentID(ctx, season.Name)
	if err != nil {
		return Code{}, nil, err
	}
	params := lobby(league.TeamLines, puuids, fmt.Sprintf(`{"series":%d,"game":%d}`, seriesID, number))
	code, err := s.createCode(ctx, tournament, params, userID, seriesID, number, 0)
	return code, missing, err
}

// TestCode makes a code for the test game and stores it for the user: a
// lobby as large as the larger side (5v5 when no side is named), open to
// the sides' accounts — anyone with the code when none is known; missing
// lists the players without a linked account and the Riot IDs Riot does
// not know. A Riot ID's account is resolved once and kept.
func (s *Service) TestCode(ctx context.Context, userID, testGameID int64) (Code, []Missing, error) {
	if err := s.codesOn(); err != nil {
		return Code{}, nil, err
	}
	sides, err := s.resolvedSides(ctx, testGameID)
	if err != nil {
		return Code{}, nil, err
	}
	size := max(len(sides[0]), len(sides[1]))
	if size == 0 {
		size = league.TeamLines
	}
	puuids, missing := []string{}, []Missing{}
	for _, side := range sides {
		for _, p := range side {
			switch {
			case p.puuid != "":
				puuids = append(puuids, p.puuid)
			case p.PlayerID != 0:
				missing = append(missing, Missing{PlayerID: p.PlayerID, Nickname: p.Nickname})
			default:
				missing = append(missing, Missing{RiotID: p.RiotID})
			}
		}
	}
	tournament, err := s.tournamentID(ctx, testTournament)
	if err != nil {
		return Code{}, nil, err
	}
	params := lobby(size, puuids, fmt.Sprintf(`{"testGame":%d}`, testGameID))
	code, err := s.createCode(ctx, tournament, params, userID, 0, 0, testGameID)
	return code, missing, err
}

// resolvedSides returns the test game's sides with each Riot ID's account
// resolved and kept, else asked again (unknown to Riot until then).
func (s *Service) resolvedSides(ctx context.Context, testGameID int64) ([2][]Participant, error) {
	sides, err := s.sides(ctx, testGameID)
	if err != nil {
		return sides, err
	}
	for _, side := range sides {
		for i := range side {
			if p := &side[i]; p.puuid == "" && p.PlayerID == 0 {
				if p.puuid, err = s.resolve(ctx, testGameID, p.RiotID); err != nil {
					return sides, err
				}
				p.Linked = p.puuid != ""
			}
		}
	}
	return sides, nil
}

// resolve returns the PUUID of a test game side's Riot ID and keeps it;
// empty when Riot does not know the Riot ID.
func (s *Service) resolve(ctx context.Context, testGameID int64, riotID string) (string, error) {
	gameName, tagLine, _ := riot.ParseRiotID(riotID) // checked when stored
	acc, err := s.riot.AccountByRiotID(ctx, gameName, tagLine)
	if errors.Is(err, riot.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("riot account %s: %w", riotID, err)
	}
	_, err = s.db.ExecContext(ctx, `UPDATE test_game_sides SET puuid = ? WHERE test_game_id = ? AND riot_id = ?`,
		acc.PUUID, testGameID, riotID)
	return acc.PUUID, err
}

// createCode asks Riot for one code of the tournament and stores it for
// the user: a series game's (seriesID, game) or a test game's.
func (s *Service) createCode(ctx context.Context, tournament int64, params riot.CodeParams, userID int64,
	seriesID int64, game int, testGameID int64) (Code, error) {
	codes, err := s.riot.CreateCodes(ctx, tournament, 1, params)
	if errors.Is(err, riot.ErrBadRequest) && len(params.AllowedParticipants) > 0 {
		return Code{}, fmt.Errorf("%w: %w", ErrAccountsRejected, err) // the parameters are fixed; the PUUIDs vary
	}
	if err != nil {
		return Code{}, fmt.Errorf("create code: %w", err)
	}
	if len(codes) != 1 || codes[0] == "" {
		return Code{}, fmt.Errorf("create code: Riot answered %d codes", len(codes))
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO tournament_codes (code, mode, tournament_id, series_id, game_number, test_game_id, created_by, created_at)
		VALUES (?, ?, ?, NULLIF(?, 0), NULLIF(?, 0), NULLIF(?, 0), ?, ?)`,
		codes[0], s.mode, tournament, seriesID, game, testGameID, userID, league.Instant(s.now())); err != nil {
		return Code{}, fmt.Errorf("store code: %w", err)
	}
	s.log.Info("tournament code created", "mode", s.mode, "code", codes[0], "series", seriesID, "game", game, "test_game", testGameID)
	stored, err := s.codes(ctx, `c.code = ?`, codes[0])
	if err != nil {
		return Code{}, err
	}
	return stored[0], nil
}

// Codes returns every stored code, of both modes, newest first.
func (s *Service) Codes(ctx context.Context) ([]Code, error) {
	return s.codes(ctx, `1`)
}

// codes returns the codes matching where, newest first, with their games.
func (s *Service) codes(ctx context.Context, where string, args ...any) ([]Code, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.code, c.mode, COALESCE(c.series_id, 0), COALESCE(c.game_number, 0), COALESCE(c.test_game_id, 0),
		       c.created_at, COALESCE(c.callback_at, ''), COALESCE(c.checked_at, ''),
		       EXISTS (SELECT 1 FROM tournament_codes n WHERE n.rowid > c.rowid
		               AND (n.series_id = c.series_id AND n.game_number = c.game_number OR n.test_game_id = c.test_game_id))
		FROM tournament_codes c
		WHERE `+where+`
		ORDER BY c.rowid DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("load codes: %w", err)
	}
	out, index := []Code{}, map[string]int{}
	for rows.Next() {
		var c Code
		if err := rows.Scan(&c.Code, &c.Mode, &c.SeriesID, &c.Game, &c.TestGameID, &c.CreatedAt, &c.CallbackAt,
			&c.CheckedAt, &c.Superseded); err != nil {
			rows.Close()
			return nil, err
		}
		index[c.Code] = len(out)
		out = append(out, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	list, err := json.Marshal(slices.Collect(maps.Keys(index)))
	if err != nil {
		return nil, err
	}
	rows, err = s.db.QueryContext(ctx, `
		SELECT g.code, g.match_id, g.played_at, g.complete, COALESCE(g.winner_team_id, 0), COALESCE(g.attached_at, ''),
		       COALESCE((SELECT sg.number FROM series_games sg WHERE sg.series_id = c.series_id AND sg.match_id = g.match_id), 0)
		FROM tournament_code_games g JOIN tournament_codes c ON c.code = g.code
		WHERE g.code IN (SELECT value FROM json_each(?))
		ORDER BY g.played_at, g.match_id`, string(list))
	if err != nil {
		return nil, fmt.Errorf("load code games: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			code string
			g    CodeGame
		)
		if err := rows.Scan(&code, &g.MatchID, &g.PlayedAt, &g.Complete, &g.WinnerTeamID, &g.AttachedAt, &g.Number); err != nil {
			return nil, err
		}
		c := &out[index[code]]
		c.Games = append(c.Games, g)
	}
	return out, rows.Err()
}

// locateSeries returns the current season and the series, its sides as
// the bracket gives them, checking that number is one of its games.
func locateSeries(ctx context.Context, db *sql.DB, seriesID int64, number int) (league.Season, league.Series, error) {
	season, err := league.LoadCurrentSeason(ctx, db)
	if errors.Is(err, league.ErrNoSeason) {
		return season, league.Series{}, league.ErrSeriesNotFound
	}
	if err != nil {
		return season, league.Series{}, err
	}
	league.ResolveBracket(season.Stages, league.Standings(season.Teams, season.Stages))
	for _, st := range season.Stages {
		for _, sr := range st.Series {
			switch {
			case sr.ID != seriesID:
			case number < 1 || number > st.BestOf:
				return season, sr, league.ErrInvalidGameNumber
			case sr.TeamA == 0 || sr.TeamB == 0:
				return season, sr, league.ErrSidesUndecided
			default:
				return season, sr, nil
			}
		}
	}
	return season, league.Series{}, league.ErrSeriesNotFound
}
