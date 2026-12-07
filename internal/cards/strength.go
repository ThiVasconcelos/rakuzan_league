package cards

import (
	"context"
	"database/sql"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// TeamStrengths is each team's strength this season for the tavern's odds
// (docs/tavern.md, Bets): the mean of its players' numbers — the
// championship Nota Rakuzan when there is one, an admin's provisional
// grade, or, until then, a temporary grade from the ranked card (the
// mean of its radar's axes, 0–99; the user, 2026-12-07: "uma nota
// temporária com base nas rankeds, não mostramos isso, mas usamos para o
// cálculo") — players without any number left out. A team with no number
// at all has no entry, and the odds treat it as even. Nothing per player
// leaves here.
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
		if p.Team == nil || !ok {
			continue
		}
		if v, ok := strengthOf(f); ok {
			sum[p.Team.ID] += v
			count[p.Team.ID]++
		}
	}
	out := make(map[int64]float64, len(sum))
	for team, s := range sum {
		out[team] = s / float64(count[team])
	}
	return out, nil
}

// strengthOf is a player's number for the odds: the card's overall when
// it has one, else the mean of the ranked radar's axes that have a score.
func strengthOf(f Front) (float64, bool) {
	if f.Overall.Value != nil {
		return float64(*f.Overall.Value), true
	}
	if f.Radar == nil {
		return 0, false
	}
	sum, n := 0.0, 0
	for _, score := range f.Radar.Scores {
		if score != nil {
			sum += float64(*score)
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return sum / float64(n), true
}
