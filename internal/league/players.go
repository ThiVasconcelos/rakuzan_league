package league

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Substitute is the roster position of a player off the starting five.
const Substitute Position = "substitute"

// SeasonPlayer is a player on a season's public lists (docs/players.md): an
// approved roster entry, or an approved free agent.
type SeasonPlayer struct {
	ID        int64
	Nickname  string
	RiotID    string // "Name#TAG"; empty without a Riot ID
	PUUID     string // empty until the Riot account is linked
	Team      *Team  // nil for a free agent; Roster is not loaded
	Position  Position
	President bool
	Linked    bool // a Discord user has claimed the player (players.user_id)
}

// LoadSeasonPlayers returns the season's players: the approved roster
// entries, by team id, in roster order (position, then nickname), each
// player on their first team only; then the approved free agents by
// nickname. Pending entries never show.
func LoadSeasonPlayers(ctx context.Context, db *sql.DB, seasonID int64) ([]SeasonPlayer, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT p.id, p.nickname, COALESCE(p.riot_game_name, ''), COALESCE(p.riot_tag_line, ''), COALESCE(p.puuid, ''),
		       p.user_id IS NOT NULL, t.id, t.tag, t.name, t.color, COALESCE(r.position, ''), r.is_president
		FROM roster_entries r
		JOIN teams t ON t.id = r.team_id
		JOIN players p ON p.id = r.player_id
		WHERE t.season_id = ? AND r.status = 'approved'
		UNION ALL
		SELECT p.id, p.nickname, COALESCE(p.riot_game_name, ''), COALESCE(p.riot_tag_line, ''), COALESCE(p.puuid, ''),
		       p.user_id IS NOT NULL, NULL, NULL, NULL, NULL, '', 0
		FROM free_agents f
		JOIN players p ON p.id = f.player_id
		WHERE f.season_id = ? AND f.status = 'approved'`, seasonID, seasonID)
	if err != nil {
		return nil, fmt.Errorf("load season players: %w", err)
	}
	defer rows.Close()
	var players []SeasonPlayer
	for rows.Next() {
		var (
			p                 SeasonPlayer
			gameName, tagLine string
			teamID            sql.NullInt64
			tag, name, color  sql.NullString
		)
		if err := rows.Scan(&p.ID, &p.Nickname, &gameName, &tagLine, &p.PUUID, &p.Linked,
			&teamID, &tag, &name, &color, &p.Position, &p.President); err != nil {
			return nil, err
		}
		if gameName != "" && tagLine != "" {
			p.RiotID = gameName + "#" + tagLine
		}
		if teamID.Valid {
			p.Team = &Team{ID: teamID.Int64, Tag: tag.String, Name: name.String, Color: color.String}
		}
		players = append(players, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(players, func(a, b SeasonPlayer) int {
		return cmp.Or(
			cmp.Compare(teamOrder(a), teamOrder(b)),
			rosterOrder(a.Position, a.Nickname, b.Position, b.Nickname),
			cmp.Compare(a.ID, b.ID),
		)
	})
	// A player on two teams stays on the first; a free agent who is also
	// rostered stays on the team.
	seen := map[int64]bool{}
	return slices.DeleteFunc(players, func(p SeasonPlayer) bool {
		dup := seen[p.ID]
		seen[p.ID] = true
		return dup
	}), nil
}

// teamOrder sorts by team id, free agents last.
func teamOrder(p SeasonPlayer) int64 {
	if p.Team == nil {
		return 1<<63 - 1
	}
	return p.Team.ID
}

// Slug is the readable part of a player's URL: the nickname in lowercase,
// accents stripped, letters and digits only, words joined by hyphens
// ("Cenoura Milanesa" → "cenoura-milanesa"). The id in the URL keeps it
// unique. A nickname with no letter or digit gives "player".
func Slug(nickname string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(nickname) {
		if base, ok := accentFold[r]; ok {
			r = base
		}
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			if gap && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			gap = false
		case r != '\'' && r != '’':
			gap = true // apostrophes join words: "D'Arc" → "darc"
		}
	}
	if b.Len() == 0 {
		return "player"
	}
	return b.String()
}

// accentFold maps lowercase Latin letters with diacritics to their base
// letter; the standard library has no Unicode decomposition.
var accentFold = func() map[rune]rune {
	m := map[rune]rune{}
	for base, accented := range map[rune]string{
		'a': "áàâãäåā", 'c': "çćč", 'e': "éèêëēė", 'i': "íìîïī", 'n': "ñń",
		'o': "óòôõöøō", 'u': "úùûüū", 'y': "ýÿ", 's': "śš", 'z': "źżž",
	} {
		for _, r := range accented {
			m[r] = base
		}
	}
	return m
}()
