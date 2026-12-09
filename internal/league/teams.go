package league

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// An admin creates, edits and removes the season's teams
// (docs/league_rules.md, Managing teams).

// Refusals of the team writes; the API answers each with its own code. The
// account flows share the ones about a team's tag, name and color (a team
// application takes the same values).
var (
	ErrInvalidTag         = errors.New("league: a team tag is 2 to 5 of A-Z and 0-9")
	ErrInvalidTeamName    = errors.New("league: a team name is 2 to 32 characters")
	ErrInvalidColor       = errors.New("league: team color fails the team color rule")
	ErrTagTaken           = errors.New("league: team tag taken this season")
	ErrSeasonStarted      = errors.New("league: the season started: no team joins")
	ErrTeamWithdrawn      = errors.New("league: team already withdrew")
	ErrNotFreeAgent       = errors.New("league: player is not on the free agent board")
	ErrInvalidDisposition = errors.New("league: every player of the team needs a disposition")
	ErrInvalidPosition    = errors.New("league: unknown position")
	ErrDuplicatePosition  = errors.New("league: starting position held twice")
)

// FreeAgentPick is an approved free agent an admin puts on a new team's
// roster, with their position (empty: not set yet).
type FreeAgentPick struct {
	PlayerID int64    `json:"playerId"`
	Position Position `json:"position"`
}

// checkPicks checks the picks' positions: known, each starting position at
// most once among them (substitutes repeat).
func checkPicks(picks []FreeAgentPick) error {
	starters := map[Position]bool{}
	for _, p := range picks {
		if p.Position == "" {
			continue
		}
		if !slices.Contains(Positions, p.Position) {
			return ErrInvalidPosition
		}
		if p.Position != Substitute {
			if starters[p.Position] {
				return ErrDuplicatePosition
			}
			starters[p.Position] = true
		}
	}
	return nil
}

// Team tag and name limits: the tag is MinTag to MaxTag of A-Z and 0-9;
// the name MinTeamName to MaxTeamName characters.
const (
	MinTag, MaxTag           = 2, 5
	MinTeamName, MaxTeamName = 2, 32
)

// TeamInput is a team as an admin, or a team application, gives it.
type TeamInput struct {
	Tag   string `json:"tag"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Validate returns in normalized — the tag in upper case, the name trimmed,
// the color in lower case — or the refusal: ErrInvalidTag,
// ErrInvalidTeamName or ErrInvalidColor (the team color rule,
// ValidateTeamColor).
func (in TeamInput) Validate() (TeamInput, error) {
	in.Tag = strings.ToUpper(strings.TrimSpace(in.Tag))
	if !ValidTeamTag(in.Tag) {
		return TeamInput{}, ErrInvalidTag
	}
	var ok bool
	if in.Name, ok = ValidName(in.Name, MinTeamName, MaxTeamName); !ok {
		return TeamInput{}, ErrInvalidTeamName
	}
	in.Color = strings.ToLower(strings.TrimSpace(in.Color))
	if ValidateTeamColor(in.Color) != nil {
		return TeamInput{}, ErrInvalidColor
	}
	return in, nil
}

// ValidTeamTag reports whether tag is MinTag to MaxTag of A-Z and 0-9.
func ValidTeamTag(tag string) bool {
	if len(tag) < MinTag || len(tag) > MaxTag {
		return false
	}
	for _, r := range tag {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// ValidName trims s and checks it is valid UTF-8 of minLen to maxLen
// characters, without control characters: a nickname, a team name.
func ValidName(s string, minLen, maxLen int) (string, bool) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < minLen || n > maxLen ||
		!utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) {
		return "", false
	}
	return s, true
}

// Started reports whether the season's first stage has begun at now: from
// then on no team joins the season or changes its tag.
func (s Season) Started(now time.Time) bool {
	return len(s.Stages) > 0 && !now.Before(s.Stages[0].StartsOn)
}

// tagTaken reports whether another team of the season has the tag.
func tagTaken(teams []Team, tag string, except int64) bool {
	return slices.ContainsFunc(teams, func(t Team) bool {
		return t.ID != except && strings.EqualFold(t.Tag, tag)
	})
}

// CreateTeam adds a team to the current season, as userID, before its first
// stage starts (ErrSeasonStarted after), with the approved free agents
// picked on its roster (ErrNotFreeAgent for anyone else; checkPicks for
// their positions), each taken off the board, and returns its id. Players
// by Riot ID join through the roster flow once the team exists.
// applicationID names the approved team application it comes from, 0 for
// none; it is only recorded. Audit: team.create ({tag, name, color,
// applicationId}) and roster.add ({player, position}) per free agent.
func CreateTeam(ctx context.Context, db *sql.DB, userID int64, in TeamInput, picks []FreeAgentPick,
	applicationID int64, now time.Time) (int64, error) {
	in, err := in.Validate()
	if err != nil {
		return 0, err
	}
	if err := checkPicks(picks); err != nil {
		return 0, err
	}
	var id int64
	err = SeasonTx(ctx, db, func(tx *sql.Tx, season Season) error {
		if season.Started(now) {
			return ErrSeasonStarted
		}
		if tagTaken(season.Teams, in.Tag, 0) {
			return ErrTagTaken
		}
		if err := tx.QueryRowContext(ctx,
			`INSERT INTO teams (season_id, tag, name, color) VALUES (?, ?, ?, ?) RETURNING id`,
			season.ID, in.Tag, in.Name, in.Color).Scan(&id); err != nil {
			return fmt.Errorf("insert team %s: %w", in.Tag, err)
		}
		subject := fmt.Sprintf("team:%d", id)
		if err := audit(ctx, tx, season.ID, userID, "team.create", subject,
			map[string]any{"tag": in.Tag, "name": in.Name, "color": in.Color, "applicationId": applicationID}, now); err != nil {
			return err
		}
		for _, p := range picks {
			res, err := tx.ExecContext(ctx, `
				UPDATE free_agents SET status = 'signed' WHERE season_id = ? AND player_id = ? AND status = 'approved'`,
				season.ID, p.PlayerID)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrNotFreeAgent
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO roster_entries (team_id, player_id, position, status) VALUES (?, ?, NULLIF(?, ''), 'approved')`,
				id, p.PlayerID, p.Position); err != nil {
				return fmt.Errorf("roster player %d: %w", p.PlayerID, err)
			}
			if err := audit(ctx, tx, season.ID, userID, "roster.add", subject,
				map[string]any{"player": p.PlayerID, "position": p.Position}, now); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// UpdateTeam sets the name, color and tag of teamID, a team of the current
// season, as userID. The tag changes only before the season starts
// (ErrSeasonStarted); a withdrawn team is left as it is (ErrTeamWithdrawn).
// Audit: team.edit ({tag, name, color, previousTag, previousName,
// previousColor}).
func UpdateTeam(ctx context.Context, db *sql.DB, userID, teamID int64, in TeamInput, now time.Time) error {
	in, err := in.Validate()
	if err != nil {
		return err
	}
	err = SeasonTx(ctx, db, func(tx *sql.Tx, season Season) error {
		i := slices.IndexFunc(season.Teams, func(t Team) bool { return t.ID == teamID })
		if i < 0 {
			return ErrTeamNotFound
		}
		team := season.Teams[i]
		switch {
		case team.Withdrawn:
			return ErrTeamWithdrawn
		// The tag changes any time (the user, 2026-12-09: "no painel de
		// admin não tá dando para mudar as siglas"; locked once the season
		// started until then): nothing keys on it — logos go by id, links
		// carry it only as where the visitor came from.
		case tagTaken(season.Teams, in.Tag, teamID):
			return ErrTagTaken
		}
		if _, err := tx.ExecContext(ctx, `UPDATE teams SET tag = ?, name = ?, color = ? WHERE id = ?`,
			in.Tag, in.Name, in.Color, teamID); err != nil {
			return fmt.Errorf("update team %d: %w", teamID, err)
		}
		return audit(ctx, tx, season.ID, userID, "team.edit", fmt.Sprintf("team:%d", teamID), map[string]string{
			"tag": in.Tag, "name": in.Name, "color": in.Color,
			"previousTag": team.Tag, "previousName": team.Name, "previousColor": team.Color}, now)
	})
	if errors.Is(err, ErrNoSeason) {
		return ErrTeamNotFound
	}
	return err
}

// Disposition is what becomes of a player when their team is removed.
type Disposition string

const (
	// DispositionRemove takes the player out of the season.
	DispositionRemove Disposition = "remove"
	// DispositionFreeAgent puts the player on the free agent board, approved.
	DispositionFreeAgent Disposition = "free_agent"
)

// Removal is what RemoveTeam did.
type Removal struct {
	// Withdrawn: the team had a result, or the tavern had bets on one of its
	// series: it stays, withdrawn, and Series counts the walkovers written.
	// Otherwise the team is gone and Series counts the series deleted.
	Withdrawn bool `json:"withdrawn"`
	Series    int  `json:"series"`
}

// RemoveTeam takes teamID, a team of the current season, out of it, as
// userID, with a disposition for each player on its approved roster
// (ErrInvalidDisposition when one is missing or unknown; pending proposals
// and signings just go). A team with no result yet, and no series the
// tavern took bets on, is deleted with its series: rounds left with an odd
// number of teams have a bye, and the admin re-pairs them with the pairings
// editor. A team with a result — or a series with tavern bets, whose ledger
// rows cannot go — withdraws: its played results stand, each remaining
// series becomes a walkover win for the opponent at once, and it stays in
// the standings marked withdrawn, never taking a playoff slot. A playoff
// series is the team's as the bracket resolves it now; one whose other side
// is undecided gets no walkover — the bracket fills it without the team.
// Tavern bets on a deleted series never happened; a walkover settles like
// any result; the MVP polls of deleted series go with them. In one
// transaction, audited: roster.remove or roster.release per player,
// series.remove or series.result (the forfeit) per series, then team.remove
// or team.withdraw ({tag, name}).
func RemoveTeam(ctx context.Context, db *sql.DB, userID, teamID int64, players map[int64]Disposition, now time.Time) (Removal, error) {
	var done Removal
	err := SeasonTx(ctx, db, func(tx *sql.Tx, season Season) error {
		i := slices.IndexFunc(season.Teams, func(t Team) bool { return t.ID == teamID })
		if i < 0 {
			return ErrTeamNotFound
		}
		team := season.Teams[i]
		if team.Withdrawn {
			return ErrTeamWithdrawn
		}
		if len(players) != len(team.Roster) {
			return ErrInvalidDisposition
		}
		for _, r := range team.Roster {
			if d := players[r.PlayerID]; d != DispositionRemove && d != DispositionFreeAgent {
				return ErrInvalidDisposition
			}
		}

		subject := fmt.Sprintf("team:%d", teamID)
		logged := func(action, subject string, detail any) error {
			return audit(ctx, tx, season.ID, userID, action, subject, detail, now)
		}

		// The players first: every entry on the team goes, pending ones too.
		if _, err := tx.ExecContext(ctx, `DELETE FROM roster_entries WHERE team_id = ?`, teamID); err != nil {
			return err
		}
		for _, table := range []string{"riot_id_requests", "signings"} {
			if _, err := tx.ExecContext(ctx, `
				UPDATE `+table+` SET status = 'cancelled', decided_at = ?
				WHERE team_id = ? AND status = 'pending'`, Instant(now), teamID); err != nil {
				return err
			}
		}
		for _, r := range team.Roster {
			action := "roster.remove"
			if players[r.PlayerID] == DispositionFreeAgent {
				action = "roster.release"
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO free_agents (season_id, player_id, status, created_at, decided_at) VALUES (?1, ?2, 'approved', ?3, ?3)
					ON CONFLICT (season_id, player_id) DO UPDATE SET status = 'approved', decided_at = excluded.decided_at`,
					season.ID, r.PlayerID, Instant(now)); err != nil {
					return fmt.Errorf("release player %d: %w", r.PlayerID, err)
				}
			}
			if err := logged(action, subject, map[string]int64{"player": r.PlayerID}); err != nil {
				return err
			}
		}

		// Its series: the ones it plays, the playoff ones as the bracket
		// resolves them now (a semifinal result locks the final's 1st, not
		// its winner's side).
		ResolveBracket(season.Stages, Standings(season.Teams, season.Stages))
		type played struct {
			stage  Stage
			series Series
		}
		var mine []played
		for _, st := range season.Stages {
			for _, s := range st.Series {
				if s.TeamA == teamID || s.TeamB == teamID {
					mine = append(mine, played{st, s})
				}
			}
		}
		withdraw := false
		for _, p := range mine {
			if p.series.Result != nil {
				withdraw = true
				break
			}
			var bets bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger WHERE series_id = ?)`, p.series.ID).
				Scan(&bets); err != nil {
				return err
			}
			if bets {
				withdraw = true
				break
			}
		}

		for _, p := range mine {
			_, _, playoff := PlayoffSlots(p.stage.Kind)
			switch {
			case p.series.Result != nil: // played: it stands
				continue
			case playoff && (!withdraw || p.series.TeamA == 0 || p.series.TeamB == 0):
				// A playoff series is never deleted, and gets no walkover
				// against a side still undecided: the bracket resolves it
				// without the team.
				continue
			}
			done.Series++
			if !withdraw {
				// Its words, games, codes, polls and book go with it (ON DELETE CASCADE).
				if _, err := tx.ExecContext(ctx, `DELETE FROM series WHERE id = ?`, p.series.ID); err != nil {
					return err
				}
				if err := logged("series.remove", fmt.Sprintf("series:%d", p.series.ID),
					map[string]int64{"teamA": p.series.TeamA, "teamB": p.series.TeamB}); err != nil {
					return err
				}
				continue
			}
			// The opponent wins by walkover.
			r := Result{Walkover: true}
			if p.series.TeamA == teamID {
				r.ScoreB = p.stage.WinsNeeded()
			} else {
				r.ScoreA = p.stage.WinsNeeded()
			}
			l := located{season: season, stage: p.stage, series: p.series}
			if err := l.writeResult(ctx, tx, p.series.TeamA, p.series.TeamB, r); err != nil {
				return err
			}
			if err := logged("series.result", fmt.Sprintf("series:%d", p.series.ID), map[string]int64{"forfeit": teamID}); err != nil {
				return err
			}
		}

		done.Withdrawn = withdraw
		detail := map[string]string{"tag": team.Tag, "name": team.Name}
		if withdraw {
			if _, err := tx.ExecContext(ctx, `UPDATE teams SET withdrawn_at = ? WHERE id = ?`, Instant(now), teamID); err != nil {
				return err
			}
			return logged("team.withdraw", subject, detail)
		}
		// Its image, signings and Riot ID requests go with it (ON DELETE CASCADE).
		if _, err := tx.ExecContext(ctx, `DELETE FROM teams WHERE id = ?`, teamID); err != nil {
			return fmt.Errorf("delete team %d: %w", teamID, err)
		}
		return logged("team.remove", subject, detail)
	})
	if errors.Is(err, ErrNoSeason) {
		return Removal{}, ErrTeamNotFound
	}
	return done, err
}
