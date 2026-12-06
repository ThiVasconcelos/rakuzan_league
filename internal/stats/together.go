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

// Played together (docs/players.md, Stats views, phase 4 — item 6): the
// league players a player queued ranked games with — on the same team of
// a stored solo or flex game — shown only between two players who both
// chose to show it (players.shares_teammates), since it reveals who
// someone plays with. Never called "duo".

// Together is the JSON body of GET /api/players/{id}/together. Shown is
// false while the player has not chosen to show it: no partner is told.
type Together struct {
	Shown   bool      `json:"shown"`
	Players []Partner `json:"players"` // by games together, most first
}

// Partner is a league player who also chose to show it, with the ranked
// games on the same team and how many the two won.
type Partner struct {
	ID       int64       `json:"id"`
	Slug     string      `json:"slug"`
	Nickname string      `json:"nickname"`
	Team     *cards.Team `json:"team"` // this season's team; null: none
	Games    int         `json:"games"`
	Wins     int         `json:"wins"`
}

// togetherMatches caps the stored games read per partner: the latest ones.
const togetherMatches = 400

// ErrPlayerNotFound means no player has the id.
var ErrPlayerNotFound = errors.New("stats: player not found")

// BuildTogether returns a player's partners. ErrPlayerNotFound when the
// player does not exist.
func BuildTogether(ctx context.Context, db *sql.DB, playerID int64) (Together, error) {
	out := Together{Players: []Partner{}}
	var (
		puuid  sql.NullString
		shares bool
	)
	err := db.QueryRowContext(ctx, `SELECT puuid, shares_teammates FROM players WHERE id = ?`, playerID).Scan(&puuid, &shares)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrPlayerNotFound
	}
	if err != nil {
		return out, err
	}
	if !shares {
		return out, nil
	}
	out.Shown = true
	if !puuid.Valid || puuid.String == "" {
		return out, nil
	}
	others, err := sharingPlayers(ctx, db, playerID)
	if err != nil {
		return out, err
	}
	for _, o := range others {
		games, wins, err := sameTeamGames(ctx, db, puuid.String, o.puuid)
		if err != nil {
			return out, err
		}
		if games == 0 {
			continue
		}
		o.Partner.Games, o.Partner.Wins = games, wins
		out.Players = append(out.Players, o.Partner)
	}
	slices.SortStableFunc(out.Players, func(a, b Partner) int { return b.Games - a.Games })
	return out, nil
}

type sharer struct {
	Partner
	puuid string
}

// sharingPlayers returns the other players who chose to show it and have a
// Riot account, with this season's team when they are on a roster.
func sharingPlayers(ctx context.Context, db *sql.DB, playerID int64) ([]sharer, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT p.id, p.nickname, p.puuid, t.id, t.tag, t.name, t.color
		FROM players p
		LEFT JOIN roster_entries r ON r.player_id = p.id AND r.status = 'approved'
		LEFT JOIN teams t ON t.id = r.team_id AND t.season_id = (SELECT id FROM seasons ORDER BY id DESC LIMIT 1)
		WHERE p.id <> ? AND p.shares_teammates = 1 AND p.puuid IS NOT NULL AND p.puuid <> ''
		ORDER BY p.id`, playerID)
	if err != nil {
		return nil, fmt.Errorf("load sharing players: %w", err)
	}
	defer rows.Close()
	var out []sharer
	for rows.Next() {
		var (
			s                sharer
			teamID           sql.NullInt64
			tag, name, color sql.NullString
		)
		if err := rows.Scan(&s.ID, &s.Nickname, &s.puuid, &teamID, &tag, &name, &color); err != nil {
			return nil, err
		}
		s.Slug = league.Slug(s.Nickname)
		if teamID.Valid && (len(out) == 0 || out[len(out)-1].ID != s.ID) {
			text, err := league.TagTextColor(color.String)
			if err != nil {
				return nil, err
			}
			s.Team = &cards.Team{ID: teamID.Int64, Tag: tag.String, Name: name.String, Color: color.String, TextColor: text}
		}
		if len(out) > 0 && out[len(out)-1].ID == s.ID {
			continue // a second roster row (a past season): the first wins
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// sameTeamGames counts the stored ranked games two accounts played on the
// same team, and the ones they won, reading the latest togetherMatches
// games they share.
func sameTeamGames(ctx context.Context, db *sql.DB, a, b string) (games, wins int, err error) {
	rows, err := db.QueryContext(ctx, `
		SELECT m.data FROM player_matches x
		JOIN player_matches y ON y.match_id = x.match_id AND y.puuid = ?
		JOIN riot_matches m ON m.match_id = x.match_id
		WHERE x.puuid = ? AND x.queue_id IN (?, ?) AND m.remake = 0
		ORDER BY m.game_start DESC
		LIMIT ?`, b, a, riot.QueueRankedSolo, riot.QueueRankedFlex, togetherMatches)
	if err != nil {
		return 0, 0, fmt.Errorf("load shared games: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return 0, 0, err
		}
		raw, err := gunzip(data)
		if err != nil {
			continue // an unreadable match counts for nothing
		}
		var m struct {
			Info struct {
				Participants []struct {
					PUUID  string  `json:"puuid"`
					TeamID float64 `json:"teamId"`
					Win    bool    `json:"win"`
				} `json:"participants"`
			} `json:"info"`
		}
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		var mine, theirs *float64
		var won bool
		for _, p := range m.Info.Participants {
			team := p.TeamID
			switch p.PUUID {
			case a:
				mine, won = &team, p.Win
			case b:
				theirs = &team
			}
		}
		if mine != nil && theirs != nil && *mine == *theirs {
			games++
			if won {
				wins++
			}
		}
	}
	return games, wins, rows.Err()
}
