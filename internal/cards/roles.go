package cards

import (
	"errors"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Per-role views (docs/players.md, Per-role views): a card, its details and
// its games at one role, each role on its own games and anchors, and the
// role the players page groups a player by.

// ErrInvalidRole means a role that is no lane.
var ErrInvalidRole = errors.New("cards: invalid role")

// RoleAll is every lane together (the user, 2026-12-06: "não teria como ter
// um eixo overall?"): each lane's games on its own anchors, the lanes'
// series combined weighted by games (combine). Not a position anywhere
// else: the Nota Rakuzan, tiles, form and the details stay per lane.
const RoleAll league.Position = "all"

// ParseRole reads a role query value: empty for none, a lane, or RoleAll.
func ParseRole(s string) (league.Position, error) {
	p := league.Position(s)
	if s != "" && p != RoleAll && laneIndex(p) < 0 {
		return "", ErrInvalidRole
	}
	return p, nil
}

// MinRoleGames is the fewest of a view's games at a role for the view to
// offer it: ranked minGames, the minimum every ranked metric needs (no
// empty radar); championship any game.
func MinRoleGames(v View) int {
	if v == ViewRanked {
		return minGames
	}
	return 1
}

// SmallSample reports whether games of a view are a small sample, as an
// axis on them is: ranked under 30, championship under 6.
func SmallSample(v View, games int) bool {
	if v == ViewRanked {
		return games < smallRanked
	}
	return games < smallLeague
}

// RoleGames is one role's games and wins in a view.
type RoleGames struct {
	Position string `json:"position"`
	Games    int    `json:"games"`
	Wins     int    `json:"wins"`
}

// CardRoles lists each view's games per role, top to support, a role
// without games at 0: the player page's role strip. Ranked counts the card
// queue's games.
type CardRoles struct {
	Ranked []RoleGames `json:"ranked"`
	League []RoleGames `json:"league"`
}

// roleGames sums played per lane, top to support.
func roleGames(played []championTotals) []RoleGames {
	out := make([]RoleGames, len(lanes))
	for i, l := range lanes {
		out[i].Position = string(l.position)
	}
	for _, c := range played {
		if i := laneIndex(c.position); i >= 0 {
			out[i].Games += c.games
			out[i].Wins += c.wins
		}
	}
	return out
}

// RoleSource is where a player's role comes from.
type RoleSource string

const (
	RoleLeague RoleSource = "league" // the role played most in this season's championship games
	RoleRoster RoleSource = "roster" // no championship game: the roster position
	RoleRanked RoleSource = "ranked" // neither (a free agent, a substitute): the card queue's main role
)

// alsoShare is the share of games, in percent, from which a second role
// shows beside the role.
const alsoShare = 20

// Role is the role the players page's Funções tab groups a player by, with
// the numbers its mini card shows there:
//
//	{"position": "mid" | null, "source": "league" | "roster" | "ranked" | null,
//	 "games": 12, "wins": 7, "share": 80.0 | null,
//	 "champion": {"id": "Ahri", "name": "Ahri"} | null,
//	 "also": {"position": "top", "share": 30.0} | null}
//
// games, wins and the main champion are at that role, in the championship
// games (league) or the card queue's ranked games (roster, ranked); share
// is that role's percent of those games, null without any; also is the
// other role with the most of them, from alsoShare percent. Every field is
// null (games 0) for a player with no role yet.
type Role struct {
	Position *string     `json:"position"`
	Source   *RoleSource `json:"source"`
	Games    int         `json:"games"`
	Wins     int         `json:"wins"`
	Share    *float64    `json:"share"`
	Champion *Champion   `json:"champion"`
	Also     *RoleShare  `json:"also"`
}

// RoleShare is a role's share of games, in percent with one decimal.
type RoleShare struct {
	Position string  `json:"position"`
	Share    float64 `json:"share"`
}

// roleOf returns a player's role: their league position when they played
// championship games this season (league, their lines there); else their
// roster position when it is a lane; else the card position, the card
// queue's most played lane. championship and ranked are their totals per
// champion and position (championship.played, playedChampions); leaguePos
// their league position, roster their roster position, lane their card
// position ("" without a Riot account).
func roleOf(championship []championTotals, leaguePos, roster league.Position, ranked []championTotals, lane league.Position) Role {
	switch {
	case len(championship) > 0:
		return roleAt(RoleLeague, leaguePos, championship)
	case laneIndex(roster) >= 0:
		return roleAt(RoleRoster, roster, ranked)
	case laneIndex(lane) >= 0:
		return roleAt(RoleRanked, lane, ranked)
	}
	return Role{}
}

// roleAt is the role at the lane p from played.
func roleAt(source RoleSource, p league.Position, played []championTotals) Role {
	r := Role{Position: ptr(string(p)), Source: &source}
	roles := roleGames(played)
	at := roles[laneIndex(p)]
	r.Games, r.Wins = at.Games, at.Wins
	if champs := byChampion(played, p); len(champs) > 0 {
		r.Champion = &champs[0].Champion
	}
	total := 0
	for _, c := range played {
		total += c.games
	}
	if total == 0 {
		return r
	}
	r.Share = ptr(percent(r.Games, total))
	var also *RoleGames
	for i, g := range roles {
		if g.Position != string(p) && (also == nil || g.Games > also.Games) {
			also = &roles[i]
		}
	}
	if 100*also.Games >= alsoShare*total {
		r.Also = &RoleShare{Position: also.Position, Share: percent(also.Games, total)}
	}
	return r
}
