package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

// TeamApplication is a captain's request to bring a new team, with its
// players, into the current season.
type TeamApplication struct {
	ID        int64               `json:"id"`
	Tag       string              `json:"tag"`
	Name      string              `json:"name"`
	Color     string              `json:"color"`
	Players   []ApplicationPlayer `json:"players"`
	Status    Status              `json:"status"`
	CreatedAt string              `json:"createdAt"`
	DecidedAt *string             `json:"decidedAt"`
	User      *UserRef            `json:"user,omitempty"` // the captain, in admin lists only
}

// ApplicationPlayer is one player a captain brings.
type ApplicationPlayer struct {
	Nickname string          `json:"nickname"`
	RiotID   string          `json:"riotId"`
	Position league.Position `json:"position"`
}

// Team application limits: each starting position at most once, up to ten
// players in all, and at least one — a captain may sign up an incomplete
// team and complete it later, adding players in the president panel or
// signing free agents (the user, 2026-12-06).
const (
	substitute           league.Position = "substitute"
	minRoster, maxRoster                 = 1, 10
)

// ApplyTeam records the user's team application for the current season,
// pending an admin. Riot IDs are checked for shape only: they are resolved
// once the team exists.
func (s *Service) ApplyTeam(ctx context.Context, userID int64, tag, name, color string, players []ApplicationPlayer) (TeamApplication, error) {
	in, err := league.TeamInput{Tag: tag, Name: name, Color: color}.Validate()
	if err != nil {
		return TeamApplication{}, err
	}
	app := TeamApplication{Tag: in.Tag, Name: in.Name, Color: in.Color}
	if app.Players, err = validRoster(players); err != nil {
		return TeamApplication{}, err
	}
	season, err := league.CurrentSeasonID(ctx, s.db)
	if err != nil {
		return TeamApplication{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TeamApplication{}, err
	}
	defer tx.Rollback()
	var pending, tagTaken bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM team_applications WHERE season_id = ?1 AND user_id = ?2 AND status = 'pending'),
		       EXISTS (SELECT 1 FROM teams WHERE season_id = ?1 AND upper(tag) = ?3)
		    OR EXISTS (SELECT 1 FROM team_applications
		               WHERE season_id = ?1 AND tag = ?3 AND status IN ('pending', 'approved'))`,
		season, userID, app.Tag).Scan(&pending, &tagTaken); err != nil {
		return TeamApplication{}, err
	}
	switch {
	case pending:
		return TeamApplication{}, ErrApplicationPending
	case tagTaken:
		return TeamApplication{}, ErrTagTaken
	}
	// Compared by riot.IDKey, as validRoster does.
	rows, err := tx.QueryContext(ctx, `
		SELECT pl.riot_game_name || '#' || pl.riot_tag_line FROM players pl
		JOIN roster_entries r ON r.player_id = pl.id
		JOIN teams t ON t.id = r.team_id
		WHERE t.season_id = ? AND pl.riot_game_name IS NOT NULL AND pl.riot_tag_line IS NOT NULL`, season)
	if err != nil {
		return TeamApplication{}, err
	}
	rostered := map[string]bool{}
	for rows.Next() {
		var riotID string
		if err := rows.Scan(&riotID); err != nil {
			rows.Close()
			return TeamApplication{}, err
		}
		rostered[riot.IDKey(riotID)] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return TeamApplication{}, err
	}
	for i, p := range app.Players {
		if rostered[riot.IDKey(p.RiotID)] {
			return TeamApplication{}, &PlayerError{Index: i, Err: ErrPlayerRostered}
		}
	}
	roster, err := json.Marshal(app.Players)
	if err != nil {
		return TeamApplication{}, err
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO team_applications (season_id, user_id, tag, name, color, players, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		season, userID, app.Tag, app.Name, app.Color, string(roster), instant(s.now())).Scan(&app.ID); err != nil {
		return TeamApplication{}, err
	}
	if err := tx.Commit(); err != nil {
		return TeamApplication{}, err
	}
	apps, err := s.applications(ctx, `a.id = ?`, app.ID)
	if err != nil {
		return TeamApplication{}, err
	}
	apps[0].User = nil
	return apps[0], nil
}

// validRoster checks a team application's players and returns them trimmed,
// with each Riot ID as Name#TAG.
func validRoster(players []ApplicationPlayer) ([]ApplicationPlayer, error) {
	if len(players) < minRoster || len(players) > maxRoster {
		return nil, ErrRosterSize
	}
	out := make([]ApplicationPlayer, len(players))
	nicknames, riotIDs := map[string]bool{}, map[string]bool{}
	starters := map[league.Position]bool{}
	for i, p := range players {
		fail := func(err error) ([]ApplicationPlayer, error) { return nil, &PlayerError{Index: i, Err: err} }
		nickname, ok := league.ValidName(p.Nickname, 1, maxNickname)
		if !ok {
			return fail(ErrInvalidNickname)
		}
		gameName, tagLine, ok := riot.ParseRiotID(p.RiotID)
		if !ok {
			return fail(ErrInvalidRiotID)
		}
		if !slices.Contains(league.Positions, p.Position) {
			return fail(ErrInvalidPosition)
		}
		riotID := gameName + "#" + tagLine
		nicknameKey, riotIDKey := strings.ToLower(nickname), riot.IDKey(riotID)
		switch {
		case nicknames[nicknameKey]:
			return fail(ErrDuplicateNickname)
		case riotIDs[riotIDKey]:
			return fail(ErrDuplicateRiotID)
		}
		nicknames[nicknameKey], riotIDs[riotIDKey] = true, true
		if p.Position != substitute {
			if starters[p.Position] {
				return fail(ErrDuplicatePosition)
			}
			starters[p.Position] = true
		}
		out[i] = ApplicationPlayer{Nickname: nickname, RiotID: riotID, Position: p.Position}
	}
	return out, nil
}

// ApproveTeamApplication records an admin's approval. It does not create the
// team yet: whether it joins the running season is an open question
// (docs/league_rules.md, Open questions). The write that creates it hands
// its players to Collect.
func (s *Service) ApproveTeamApplication(ctx context.Context, adminID, id int64) error {
	return s.decide(ctx, "team_applications", id, StatusApproved, valid(adminID), ErrApplicationNotFound)
}

// RejectTeamApplication turns a pending team application down.
func (s *Service) RejectTeamApplication(ctx context.Context, adminID, id int64) error {
	return s.decide(ctx, "team_applications", id, StatusRejected, valid(adminID), ErrApplicationNotFound)
}

// PendingTeamApplications returns the pending team applications of the
// current season, oldest first, with their captain.
func (s *Service) PendingTeamApplications(ctx context.Context) ([]TeamApplication, error) {
	season, err := league.CurrentSeasonID(ctx, s.db)
	if errors.Is(err, league.ErrNoSeason) {
		return []TeamApplication{}, nil
	}
	if err != nil {
		return nil, err
	}
	return s.applications(ctx, `a.season_id = ? AND a.status = 'pending' ORDER BY a.id`, season)
}

// ApprovedTeamApplications returns the approved team applications of the
// current season no team was created from yet — none of the season's teams
// has their tag —, oldest first, with their captain: what an admin's "create
// from application" offers (docs/league_rules.md, Managing teams).
func (s *Service) ApprovedTeamApplications(ctx context.Context) ([]TeamApplication, error) {
	season, err := league.CurrentSeasonID(ctx, s.db)
	if errors.Is(err, league.ErrNoSeason) {
		return []TeamApplication{}, nil
	}
	if err != nil {
		return nil, err
	}
	return s.applications(ctx, `a.season_id = ?1 AND a.status = 'approved'
		AND NOT EXISTS (SELECT 1 FROM teams t WHERE t.season_id = ?1 AND upper(t.tag) = a.tag) ORDER BY a.id`, season)
}

// applications loads the team applications matching where, which may end in
// ORDER BY, with their captain.
func (s *Service) applications(ctx context.Context, where string, args ...any) ([]TeamApplication, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.tag, a.name, a.color, a.players, a.status, a.created_at, a.decided_at,
		       u.id, u.discord_id, u.name
		FROM team_applications a JOIN users u ON u.id = a.user_id
		WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("load team applications: %w", err)
	}
	defer rows.Close()
	out := []TeamApplication{}
	for rows.Next() {
		var (
			a       TeamApplication
			players string
			decided sql.NullString
			u       UserRef
		)
		if err := rows.Scan(&a.ID, &a.Tag, &a.Name, &a.Color, &players, &a.Status, &a.CreatedAt, &decided,
			&u.ID, &u.DiscordID, &u.Name); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(players), &a.Players); err != nil {
			return nil, fmt.Errorf("team application %d players: %w", a.ID, err)
		}
		a.DecidedAt, a.User = nullable(decided), &u
		out = append(out, a)
	}
	return out, rows.Err()
}
