package stats

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// Ranked lane matchups by champion (docs/players.md, Stats views, phase 4
// — item 12): the champions the player faced in lane (the other team's
// player at the same position) over the ranked view's games at the role,
// with their record, from minMatchupGames games — never sorted by win
// rate. An explicit exception to showing an opponent's champion; never an
// opponent's name (docs/riot_data.md, Riot policy constraints).

// keyOpponentChampion is the per-game detail (card_game_details) that
// holds the lane opponent's championId.
const keyOpponentChampion = "opponentChampionId"

// minMatchupGames is the fewest games against a champion for it to show.
const minMatchupGames = 5

// Matchups is the JSON body of GET /api/players/{id}/matchups.
type Matchups struct {
	Position *string   `json:"position"` // the lane the games are at; null when the view counts every game
	Games    int       `json:"games"`    // the view's games whose lane opponent is known
	MinGames int       `json:"minGames"`
	Matchups []Matchup `json:"matchups"` // most games first, then by name
}

// Matchup is one opponent champion: games against it and the wins.
type Matchup struct {
	Champion cards.Champion `json:"champion"`
	Games    int            `json:"games"`
	Wins     int            `json:"wins"`
}

// BuildMatchups counts the lane opponents of the player's ranked view at
// the role ("" for the view's own position; ErrTooFewRoleGames when the
// view does not offer it).
func BuildMatchups(ctx context.Context, db *sql.DB, playerID int64, role league.Position) (Matchups, error) {
	v, err := loadView(ctx, db, playerID, Ranked, role)
	if err != nil {
		return Matchups{}, err
	}
	out := Matchups{Position: v.details.Position, MinGames: minMatchupGames, Matchups: []Matchup{}}
	if v.details.Status != StatusOK {
		return out, nil
	}
	counts := map[int]*Matchup{}
	for _, g := range v.games {
		id, ok := g.values[keyOpponentChampion]
		if !ok {
			continue
		}
		out.Games++
		key := int(id)
		m := counts[key]
		if m == nil {
			m = &Matchup{Champion: cards.ChampionOf(key, "")}
			counts[key] = m
		}
		m.Games++
		if g.win {
			m.Wins++
		}
	}
	for _, m := range counts {
		if m.Games >= minMatchupGames {
			out.Matchups = append(out.Matchups, *m)
		}
	}
	slices.SortFunc(out.Matchups, func(a, b Matchup) int {
		if a.Games != b.Games {
			return b.Games - a.Games
		}
		return strings.Compare(a.Champion.Name, b.Champion.Name)
	})
	return out, nil
}
