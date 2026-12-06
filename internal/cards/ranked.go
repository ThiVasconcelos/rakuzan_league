package cards

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// The ranked view (docs/riot_data.md, Ranked view): the median of the card
// queue's games per metric, shrunk toward the position's typical value
// (score 60), never compared with league players. A metric with a length
// curve (CS/min) scores each game as one of typical length; the card shows
// the value as played.

// smallRanked marks a ranked axis resting on fewer games than this.
const smallRanked = 30

var rankedRules = rules{
	minMetricGames: minGames,
	minAxisGames:   minGames,
	smallBelow:     smallRanked,
	agg:            func(m Metric) Agg { return m.Agg },
}

// RankedAxes scores a player's ranked games on b: rows are the card
// queue's usable games, cardPosition the card's position. The axes use the
// games at the card position when it has minGames of them; else the games
// at the lane with the most, when that lane has minGames; else every game,
// with the card position's anchors.
func RankedAxes(b *Benchmarks, rows []Row, cardPosition league.Position) *AxisSeries {
	pos, games := axesGames(rows, cardPosition)
	aggs := make([]*aggregate, len(Metrics))
	for i, m := range Metrics {
		pb := b.position(m, pos)
		if pb == nil {
			continue
		}
		g := &aggregate{anchors: pb.anchors(m)}
		var real, xs []float64 // as played; scored (CS/min at typical length)
		for _, r := range games {
			v := r.Values[i]
			if v.Valid {
				g.known++
			}
			if m.Counts(v) {
				real = append(real, v.Float64)
				xs = append(xs, pb.Length.adjust(v.Float64, r.Minutes))
			}
		}
		if g.n = len(xs); g.n > 0 {
			agg := mean
			if m.Agg == AggMedian {
				agg = median
			}
			g.real = agg(real)
			g.score = pb.score(shrink(agg(xs), pb.Typical, g.n, b.Metrics[m.Column].K, m.Agg), m.LowerIsBetter)
		}
		aggs[i] = g
	}
	return assemble(pos, len(games), aggs, rankedRules)
}

// rankedAll is the overall ranked series (RoleAll): the lanes with minGames
// of rows, each on its own anchors, combined; nil when no lane has them
// (the caller falls back to every game on the card position).
func rankedAll(b *Benchmarks, rows []Row) *AxisSeries {
	var series []*AxisSeries
	for _, l := range lanes {
		if games := rowsAt(rows, l.position); len(games) >= minGames {
			series = append(series, RankedAxes(b, games, l.position))
		}
	}
	return combine(series, rankedRules)
}

// axesGames picks the position whose anchors score the ranked axes and the
// games behind them.
func axesGames(rows []Row, cardPosition league.Position) (league.Position, []Row) {
	if games := rowsAt(rows, cardPosition); cardPosition != "" && len(games) >= minGames {
		return cardPosition, games
	}
	var best []Row
	for _, l := range lanes {
		if games := rowsAt(rows, l.position); len(games) > len(best) {
			best = games
		}
	}
	if len(best) >= minGames {
		return best[0].Position, best
	}
	return cardPosition, rows
}

func mean(xs []float64) float64 {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

// rankedQuery loads an account's usable games in a queue as Rows.
var rankedQuery = func() string {
	cols := []string{"COALESCE(position, '')", "time_played", "win", "champion_id", "COALESCE(champion_name, '')"}
	for _, m := range Metrics {
		cols = append(cols, m.Column)
	}
	return "SELECT " + strings.Join(cols, ", ") + " FROM card_games WHERE puuid = ? AND queue_id = ? AND usable = 1"
}()

// rankedRows returns the usable games of puuid in q.
func rankedRows(ctx context.Context, db *sql.DB, puuid string, q queue) ([]Row, error) {
	rows, err := db.QueryContext(ctx, rankedQuery, puuid, q.id)
	if err != nil {
		return nil, fmt.Errorf("load ranked card games: %w", err)
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		r := Row{PUUID: puuid, Values: make([]sql.NullFloat64, len(Metrics))}
		var (
			seconds, key int
			name         string
		)
		dest := []any{&r.Position, &seconds, &r.Win, &key, &name}
		for i := range r.Values {
			dest = append(dest, &r.Values[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		r.Minutes, r.Champion = float64(seconds)/60, ChampionOf(key, name)
		out = append(out, r)
	}
	return out, rows.Err()
}
