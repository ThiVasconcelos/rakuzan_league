package cards

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// AxisSeries is one radar series of the card (docs/players.md, AxisSeries):
// the ranked series or the championship one, on the same scale.
//
//	{
//	  "games": 200,
//	  "position": "mid" | null,
//	  "values": {"farming": AxisValue | null, …},   // every axis, radar order
//	  "missing": {"precision": "few_skillshots"}     // one reason per null axis
//	}
//
// games: ranked, the axes games; league, the games at the league position.
// position: whose anchors score the series.
type AxisSeries struct {
	Games    int              `json:"games"`
	Position *string          `json:"position"`
	Values   AxisValues       `json:"values"`
	Missing  map[Axis]Missing `json:"missing"`
}

// AxisValues holds every axis, null when it does not show; it marshals in
// radar order.
type AxisValues map[Axis]*AxisValue

func (v AxisValues) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, a := range Axes {
		if i > 0 {
			buf.WriteByte(',')
		}
		val, err := json.Marshal(v[a])
		if err != nil {
			return nil, err
		}
		buf.WriteString(`"` + string(a) + `":`)
		buf.Write(val)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// AxisValue is one axis of a series: the rounded weighted mean of its
// counting metrics' scores. games is the most known games among those
// metrics; small marks a sample below the view's threshold.
type AxisValue struct {
	Score   int           `json:"score"`
	Kind    AxisKind      `json:"kind"`
	Games   int           `json:"games"`
	Small   bool          `json:"small"`
	Metrics []MetricValue `json:"metrics"` // headline first
}

// MetricValue is one counting metric of an axis: its real value, before
// shrinkage (percentages 0–100 with one decimal, others two decimals), its
// score after shrinkage and its anchors at the series' position.
type MetricValue struct {
	Key     string   `json:"key"`
	Value   float64  `json:"value"`
	Unit    Unit     `json:"unit"`
	Agg     Agg      `json:"agg"`
	Score   int      `json:"score"`
	Anchors *Anchors `json:"anchors"`
}

// Anchors are a metric's knots at a position, from benchmarks.json, in the
// unit its value shows in: the values that score 30 (floor), 60 (typical)
// and 99 (excellence) — never the Nota Rakuzan's league-lowest anchor.
type Anchors struct {
	Floor      float64 `json:"floor"`
	Typical    float64 `json:"typical"`
	Excellence float64 `json:"excellence"`
}

// anchors are m's anchors on the scale s.
func (s *Scale) anchors(m Metric) *Anchors {
	return &Anchors{Floor: display(m, s.Floor), Typical: display(m, s.Typical), Excellence: display(m, s.Excellence)}
}

// Missing says why an axis does not show.
type Missing string

const (
	MissingNotEnoughGames Missing = "not_enough_games" // no metric has the view's minimum
	MissingFewSkillshots  Missing = "few_skillshots"   // precision: no game with a hit
	MissingNoData         Missing = "no_data"          // the games hold no such stat (typed scoreboards)
	MissingNotApplicable  Missing = "not_applicable"   // no metric of the axis is scored at the position (support farming)
)

// aggregate is one metric over a view's games.
type aggregate struct {
	n       int      // games that count (Metric.Counts)
	known   int      // games where the metric is known, a precision 0 included
	real    float64  // the median or mean, unshrunk: what the player did
	score   float64  // on the axis scale, after shrinkage; unrounded
	anchors *Anchors // the scale it is scored on
}

// rules are a view's thresholds.
type rules struct {
	minMetricGames int // known games for a metric to count
	minAxisGames   int // games behind an axis for it to show
	smallBelow     int // an axis on fewer games is small
	agg            func(Metric) Agg
}

// assemble builds a series from its metrics' aggregates at pos, nil where
// a metric is not scored there; games is the number of games behind it.
func assemble(pos league.Position, games int, aggs []*aggregate, r rules) *AxisSeries {
	s := &AxisSeries{Games: games, Values: AxisValues{}, Missing: map[Axis]Missing{}}
	if pos != "" {
		s.Position = ptr(string(pos))
	}
	for _, a := range Axes {
		var v *AxisValue
		missing := MissingNotApplicable
		if a.appliesAt(pos) {
			v, missing = axisValue(a, aggs, games, r)
		}
		s.Values[a] = v
		if v == nil {
			s.Missing[a] = missing
		}
	}
	return s
}

// appliesAt reports whether some metric of a scores at the lane p; any
// axis applies where p is no lane (the overall role, every lane together).
// Farming does not apply at support (the user, 2026-12-07: "quando a role
// for sup não mostra farm, só no overall"): a support's card leaves the
// axis empty, not_applicable; the overall role still scores it.
func (a Axis) appliesAt(p league.Position) bool {
	if a == Farming && p == "support" {
		return false
	}
	return laneIndex(p) < 0 || slices.ContainsFunc(Metrics, func(m Metric) bool { return m.Axis == a && m.ScoredAt(p) })
}

// axisValue is axis a over a view's games. Precision counts only the games
// with a hit, however few once the view has its minimum games: shrinkage
// and the small flag handle a short list (the user, 2026-12-05).
func axisValue(a Axis, aggs []*aggregate, games int, r rules) (*AxisValue, Missing) {
	v := &AxisValue{Kind: a.Kind(), Metrics: []MetricValue{}}
	var sum, weights float64
	known := false
	minMetric, minAxis := r.minMetricGames, r.minAxisGames
	if a == Precision {
		minMetric, minAxis = 1, 1
	}
	for i, m := range Metrics {
		g := aggs[i]
		if m.Axis != a || g == nil {
			continue
		}
		known = known || g.known > 0
		if g.n < minMetric {
			continue
		}
		score := roundScore(g.score)
		v.Metrics = append(v.Metrics, MetricValue{Key: m.Key, Value: display(m, g.real), Unit: m.Unit, Agg: r.agg(m),
			Score: score, Anchors: g.anchors})
		sum += m.Weight * float64(score)
		weights += m.Weight
		v.Games = max(v.Games, g.n)
	}
	switch {
	case !known && games >= r.minAxisGames:
		return nil, MissingNoData
	case games < r.minAxisGames:
		return nil, MissingNotEnoughGames
	case a == Precision && weights == 0:
		return nil, MissingFewSkillshots
	case weights == 0 || v.Games < minAxis:
		return nil, MissingNotEnoughGames
	}
	v.Score = int(math.Round(sum / weights))
	v.Small = v.Games < r.smallBelow
	return v, ""
}

// combine merges one series per lane into the overall series (RoleAll):
// no position, the games summed, each axis the games-weighted mean of the
// lanes' scores where it shows, each metric likewise (its anchors differ
// per lane, so none), small by the view's threshold on the summed games;
// an axis no lane shows keeps the reason they agree on, else
// not_enough_games. Nil series and empty ones are skipped; nil without
// any.
func combine(series []*AxisSeries, r rules) *AxisSeries {
	var parts []*AxisSeries
	for _, s := range series {
		if s != nil && s.Games > 0 {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	out := &AxisSeries{Values: AxisValues{}, Missing: map[Axis]Missing{}}
	for _, s := range parts {
		out.Games += s.Games
	}
	for _, a := range Axes {
		var (
			sum, weight float64
			games       int
			metrics     = map[string]*MetricValue{}
			order       []string
			msum, mw    = map[string]float64{}, map[string]float64{}
			missing     Missing
			agree       = true
		)
		for _, s := range parts {
			v := s.Values[a]
			if v == nil {
				if missing == "" {
					missing = s.Missing[a]
				} else if missing != s.Missing[a] {
					agree = false
				}
				continue
			}
			w := float64(s.Games)
			sum += w * float64(v.Score)
			weight += w
			games += v.Games
			for _, m := range v.Metrics {
				if metrics[m.Key] == nil {
					metrics[m.Key] = &MetricValue{Key: m.Key, Unit: m.Unit, Agg: m.Agg}
					order = append(order, m.Key)
				}
				msum[m.Key] += w * m.Value
				msum[m.Key+"#score"] += w * float64(m.Score)
				mw[m.Key] += w
			}
		}
		if weight == 0 {
			if !agree || missing == "" {
				missing = MissingNotEnoughGames
			}
			out.Values[a] = nil
			out.Missing[a] = missing
			continue
		}
		v := &AxisValue{Kind: a.Kind(), Score: int(math.Round(sum / weight)), Games: games, Small: games < r.smallBelow, Metrics: []MetricValue{}}
		for _, k := range order {
			m := metrics[k]
			m.Value = round(msum[k]/mw[k], 2)
			m.Score = int(math.Round(msum[k+"#score"] / mw[k]))
			v.Metrics = append(v.Metrics, *m)
		}
		out.Values[a] = v
	}
	return out
}

// display is a metric's value as the card shows it: a share in percent with
// one decimal, anything else with two.
func display(m Metric, x float64) float64 {
	if m.Unit == UnitPercent {
		return round(100*x, 1)
	}
	return round(x, 2)
}
