package cards

import (
	"context"
	"database/sql"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// TeamStrengths is each team's strength this season for the tavern's odds
// (docs/tavern.md, Bets): the mean card overall of its players — the
// championship Nota Rakuzan when there is one, an admin's provisional
// grade, or the ranked-derived card until then — players without a number
// left out. A team with no number at all has no entry, and the odds treat
// it as even. Nothing per player leaves here.
func TeamStrengths(ctx context.Context, db *sql.DB) (map[int64]float64, error) {
	season, err := league.CurrentSeasonID(ctx, db)
	if err != nil {
		return nil, err
	}
	players, err := league.LoadSeasonPlayers(ctx, db, season)
	if err != nil {
		return nil, err
	}
	fronts, err := Fronts(ctx, db, players)
	if err != nil {
		return nil, err
	}
	sum := map[int64]float64{}
	count := map[int64]int{}
	for _, p := range players {
		f, ok := fronts[p.ID]
		if p.Team == nil || !ok || f.Overall.Value == nil {
			continue
		}
		sum[p.Team.ID] += float64(*f.Overall.Value)
		count[p.Team.ID]++
	}
	out := make(map[int64]float64, len(sum))
	for team, s := range sum {
		out[team] = s / float64(count[team])
	}
	return out, nil
}
