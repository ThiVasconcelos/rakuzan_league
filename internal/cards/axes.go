package cards

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// rankedAxes returns self's radar values and how many peers they compare
// with: the subjects with enough games at self's position, each in their
// own card queue, self included.
func rankedAxes(ctx context.Context, db *sql.DB, self *subject, subjects []*subject) (map[Axis]int, int, error) {
	var peers []*subject
	for _, s := range subjects {
		if s.enough && s.position == self.position {
			peers = append(peers, s)
		}
	}
	if err := loadAxisInputs(ctx, db, peers); err != nil {
		return nil, 0, err
	}
	return axisValues(self, peers), len(peers), nil
}

// sumsQuery sums each metric over the games where it is known: SQL TOTAL
// and COUNT skip NULL.
var sumsQuery = func() string {
	cols := []string{"puuid", "queue_id", "COALESCE(position, '')"}
	for _, m := range metrics {
		cols = append(cols, "TOTAL("+m.column+")", "COUNT("+m.column+")")
	}
	return "SELECT " + strings.Join(cols, ", ") + cardGames + " GROUP BY puuid, queue_id, position"
}()

// loadAxisInputs sets each peer's metric sums over the games behind their
// axes (subject.inAxes).
func loadAxisInputs(ctx context.Context, db *sql.DB, peers []*subject) error {
	byPUUID := map[string]*subject{}
	for _, p := range peers {
		p.sums, p.known = make([]float64, len(metrics)), make([]int, len(metrics))
		byPUUID[p.puuid] = p
	}
	rows, err := db.QueryContext(ctx, sumsQuery, puuidList(peers))
	if err != nil {
		return fmt.Errorf("sum card metrics: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			puuid    string
			queueID  int
			position league.Position
			sums     = make([]float64, len(metrics))
			known    = make([]int, len(metrics))
		)
		dest := []any{&puuid, &queueID, &position}
		for i := range metrics {
			dest = append(dest, &sums[i], &known[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		p := byPUUID[puuid]
		if !p.inAxes(queueID, position) {
			continue
		}
		for i := range metrics {
			p.sums[i] += sums[i]
			p.known[i] += known[i]
		}
	}
	return rows.Err()
}

// axisValues returns self's radar values among peers, self included. Per
// metric, self scores the percentile of their mean among the peers' means;
// an axis is the rounded mean of its metrics' scores. A metric counts only
// with minGames known values, and an axis with no metric counting is left
// out (not enough data).
func axisValues(self *subject, peers []*subject) map[Axis]int {
	sums, counts := map[Axis]float64{}, map[Axis]int{}
	for i, m := range metrics {
		if self.known[i] < minGames {
			continue
		}
		var values []float64
		for _, p := range peers {
			if p.known[i] >= minGames {
				values = append(values, p.mean(i))
			}
		}
		sums[m.axis] += percentile(self.mean(i), values, m.lowerIsBetter)
		counts[m.axis]++
	}
	out := make(map[Axis]int, len(counts))
	for a, n := range counts {
		out[a] = int(math.Round(sums[a] / float64(n)))
	}
	return out
}

// mean is the subject's mean of metrics[i] over the games where it is known.
func (s *subject) mean(i int) float64 { return s.sums[i] / float64(s.known[i]) }

// percentile is the mid-rank percentile of v among values, v included:
// 100 × (values worse than v + half of those equal to v) / len(values).
// A lone value scores 50, two distinct values 25 and 75; n distinct values
// run from 50/n to 100 − 50/n, so nobody scores 0 or 100.
func percentile(v float64, values []float64, lowerIsBetter bool) float64 {
	worse, equal := 0, 0
	for _, x := range values {
		switch {
		case x == v:
			equal++
		case (x < v) != lowerIsBetter:
			worse++
		}
	}
	return 100 * (float64(worse) + float64(equal)/2) / float64(len(values))
}
