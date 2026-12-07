package cards

import (
	"context"
	"database/sql"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// TeamStrengths is each team's strength this season for the tavern's odds
// (docs/tavern.md, Bets): the median of its starters' numbers (strengthOf:
// the championship Nota Rakuzan once computed, else a temporary grade from
// the ranked card — the mean of its radar's axes, 0–99, used for the odds
// and never shown; never an admin's provisional grade), each held to
// [StrengthFloor, StrengthCeiling] so one player cannot carry or sink a
// roster. Substitutes and players without a number are left out; a team
// with fewer than MinStrengthPlayers numbers has no entry, and the odds
// treat it as even. Nothing per player leaves here. (Reviewed 2026-12-07:
// before, the plain mean of every roster player, admin grades included.)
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
	numbers := map[int64][]float64{}
	for _, p := range players {
		f, ok := fronts[p.ID]
		if p.Team == nil || !ok || p.Position == league.Substitute {
			continue
		}
		if v, ok := strengthOf(f); ok {
			numbers[p.Team.ID] = append(numbers[p.Team.ID], min(max(v, StrengthFloor), StrengthCeiling))
		}
	}
	out := make(map[int64]float64, len(numbers))
	for team, vs := range numbers {
		if len(vs) >= MinStrengthPlayers {
			out[team] = median(vs)
		}
	}
	return out, nil
}

// The odds' guards on each player's number and on a team's sample.
const (
	StrengthFloor      = 50.0
	StrengthCeiling    = 85.0
	MinStrengthPlayers = 3
)

// strengthOf is a player's number for the odds (the user, 2026-12-07:
// "vamos usar as rankeds e, caso tenha histórico de desempenho do camp,
// os dados do camp"; "não usa as notas provisórias do admin"): the
// championship Nota Rakuzan once it is computed (3+ championship games
// at the position), else the mean of the card radar's axes that have a
// score — the ranked radar until championship games lead the card. An
// admin's provisional grade never counts.
func strengthOf(f Front) (float64, bool) {
	if f.Overall.Value != nil && (f.Overall.Status == OverallProvisional || f.Overall.Status == OverallOK) {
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
