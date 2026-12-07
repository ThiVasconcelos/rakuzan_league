import { type CSSProperties, type ReactNode, useLayoutEffect, useRef } from 'react'
import type { AxisValue, View } from './api'
import { useTip } from './useTip'

// Port of the design manual's radar (design-manual/manual.js; README →
// Data viz). Axes run 1–99 on one scale for both series: ranked in series 1
// with circle markers, championship in series 2 with squares, so identity
// never rests on color alone. A null value is a gap — no marker, and the
// outline breaks there — never a 0. A marker on a small sample is hollow.
// The focused series draws on top; the other stays faint behind it. Each
// axis label is a button that names every series' value and opens the
// axis's info tooltip; labels that would overlap move apart (spread). An
// sr-only table carries the values too.

export interface RadarSeries {
  view: View
  name: string
  values: (AxisValue | null)[] // one per axis, in radar order
}

export interface RadarAxis {
  name: string
  label: ReactNode // what the label shows: the name, the focused score, a real value
  readout: string // its accessible name: every series' value
  tip: ReactNode
}

interface Props {
  axes: RadarAxis[]
  series: RadarSeries[]
  focus: View
  shown: boolean // the series grow from the center once shown
  replay?: string // another value (a role) draws the series anew, growing again
  caption: string // the sr-only table's caption
  heading: string // the sr-only table's first column
  empty: string // a value with not enough data, in the table
  small: string // the legend's key for a small sample
  even?: boolean // no series behind another: two players compared (Compare.tsx)
}

// The chart's box in SVG units; the polygon's radius and where labels sit.
// Square, with 63 units past the top and bottom labels: what a two-line
// label needs when the card sizes the chart by its height.
const WIDTH = 300
const HEIGHT = 300
const RADIUS = 80
const LABEL_AT = RADIUS + 7
const RINGS = [0.25, 0.5, 0.75, 1]
const SERIES_COLOR: Record<View, string> = { ranked: '--color-series-1', league: '--color-series-2' }

// Space kept between two labels moved apart.
const LABEL_GAP_PX = 2

const angle = (i: number, n: number) => -Math.PI / 2 + (i * 2 * Math.PI) / n
const at = (i: number, n: number, r: number) => [Math.cos(angle(i, n)) * r, Math.sin(angle(i, n)) * r]
const points = (pairs: number[][]) => pairs.map((p) => p.map((v) => v.toFixed(1)).join(',')).join(' ')

// Nine axes leave little room between neighbors, and a label holds up to
// four lines on a narrow card. From the top down, a label that would cover
// one above it beside it moves down below it (--nudge); the radar grows by
// what then passes the chart's bottom (--spill: padding on the radar, as a
// margin on the chart would feed back into its aspect ratio). Layout boxes,
// never client rects: the card's flip and tilt would skew them.
function spread(radar: HTMLElement, chart: HTMLElement) {
  const boxes = [...chart.querySelectorAll<HTMLElement>('.radar__label')]
    .map((el) => {
      const width = el.offsetWidth
      const height = el.offsetHeight
      const left = el.offsetLeft + Number(el.dataset.anchorX) * width
      const top = el.offsetTop + Number(el.dataset.anchorY) * height
      return { el, left, right: left + width, height, natural: top, top }
    })
    .sort((a, b) => a.natural - b.natural)
  let bottom = chart.clientHeight
  boxes.forEach((box, i) => {
    for (const above of boxes.slice(0, i)) {
      if (above.left < box.right && box.left < above.right) box.top = Math.max(box.top, above.top + above.height + LABEL_GAP_PX)
    }
    box.el.style.setProperty('--nudge', `${box.top - box.natural}px`)
    bottom = Math.max(bottom, box.top + box.height)
  })
  radar.style.setProperty('--spill', `${bottom - chart.clientHeight}px`)
}

export function Radar({ axes, series, focus, shown, replay = '', caption, heading, empty, small, even }: Props) {
  const n = axes.length
  const ring = (scale: number) => points(axes.map((_, i) => at(i, n, RADIUS * scale)))
  // Focused series last, so it draws on top.
  const ordered = [...series].sort((a, b) => Number(a.view === focus) - Number(b.view === focus))
  const anySmall = series.some((s) => s.values.some((v) => v?.small))
  const radar = useRef<HTMLDivElement>(null)
  const chart = useRef<HTMLDivElement>(null)

  // Again whenever the chart or a label changes size: a narrower card, a
  // web font loading, another series' numbers.
  useLayoutEffect(() => {
    const [outer, box] = [radar.current, chart.current]
    if (!outer || !box) return
    const observer = new ResizeObserver(() => spread(outer, box))
    observer.observe(box)
    for (const label of box.querySelectorAll('.radar__label')) observer.observe(label)
    return () => observer.disconnect()
  }, [axes])

  return (
    <div className="radar" ref={radar} data-shown={shown || undefined}>
      {series.length > 0 && (
        <ul className="legend">
          {series.map((s) => (
            <li
              key={s.view}
              className={s.view === 'league' ? 'legend__item legend__item--square' : 'legend__item'}
              style={{ '--series': `var(${SERIES_COLOR[s.view]})` } as CSSProperties}
            >
              {s.name}
            </li>
          ))}
          {anySmall && <li className="legend__item legend__item--hollow">{small}</li>}
        </ul>
      )}
      <div className="radar__chart" ref={chart}>
        <svg viewBox={`${-WIDTH / 2} ${-HEIGHT / 2} ${WIDTH} ${HEIGHT}`} aria-hidden="true">
          {RINGS.map((r) => (
            <polygon key={r} className="radar__grid" points={ring(r)} />
          ))}
          {axes.map((axis, i) => {
            const [x, y] = at(i, n, RADIUS)
            return <line key={axis.name} className="radar__grid" x1={0} y1={0} x2={x.toFixed(1)} y2={y.toFixed(1)} />
          })}
          {ordered.map((s) => {
            const known = s.values.flatMap((v, i) => (v ? [{ i, v, xy: at(i, n, (RADIUS * v.score) / 100) }] : []))
            // The outline only joins neighboring axes that both have a value.
            const edges = known.filter(({ i }) => s.values[(i + 1) % n] !== null && n > 1)
            return (
              <g
                key={`${s.view}:${replay}`}
                className={even || s.view === focus ? 'radar__series' : 'radar__series radar__series--back'}
                style={{ '--i': s.view === 'ranked' ? 0 : 1, '--series': `var(${SERIES_COLOR[s.view]})` } as CSSProperties}
              >
                {known.length >= 3 && <polygon className="radar__area" points={points(known.map((k) => k.xy))} />}
                {edges.map(({ i, xy }) => {
                  const next = s.values[(i + 1) % n]
                  const [x2, y2] = at((i + 1) % n, n, (RADIUS * (next?.score ?? 0)) / 100)
                  return (
                    <line
                      key={i}
                      className="radar__edge"
                      x1={xy[0].toFixed(1)}
                      y1={xy[1].toFixed(1)}
                      x2={x2.toFixed(1)}
                      y2={y2.toFixed(1)}
                    />
                  )
                })}
                {known.map(({ i, v, xy: [x, y] }) => {
                  const className = v.small ? 'radar__point radar__point--small' : 'radar__point'
                  return s.view === 'ranked' ? (
                    <circle key={i} className={className} cx={x.toFixed(1)} cy={y.toFixed(1)} r={4} />
                  ) : (
                    <rect key={i} className={className} x={(x - 4).toFixed(1)} y={(y - 4).toFixed(1)} width={8} height={8} />
                  )
                })}
              </g>
            )
          })}
        </svg>
        {axes.map((axis, i) => (
          <AxisLabel key={axis.name} axis={axis} index={i} count={n} />
        ))}
      </div>
      <div className="sr-only">
        <table>
          <caption>{caption}</caption>
          <thead>
            <tr>
              <th scope="col">{heading}</th>
              {series.map((s) => (
                <th key={s.view} scope="col">
                  {s.name}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {axes.map((axis, i) => (
              <tr key={axis.name}>
                <th scope="row">{axis.name}</th>
                {series.map((s) => (
                  <td key={s.view}>{s.values[i]?.score ?? empty}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

// The mini card's radar (design-manual → Mini card): the shape alone in the
// series' color, with the outer ring; a null score breaks the outline. The
// summary of the strongest axes is its accessible name and its hover text.
export function MiniRadar({ view, scores, summary }: { view: View; scores: (number | null)[]; summary: string }) {
  const n = scores.length
  const r = 20
  const known = scores.flatMap((s, i) => (s === null ? [] : [at(i, n, (r * s) / 100)]))
  return (
    <svg
      className="mini-radar"
      viewBox={`${-r - 2} ${-r - 2} ${2 * r + 4} ${2 * r + 4}`}
      role="img"
      aria-label={summary}
      style={{ '--series': `var(${SERIES_COLOR[view]})` } as CSSProperties}
    >
      <title>{summary}</title>
      <polygon className="mini-radar__ring" points={points(scores.map((_, i) => at(i, n, r)))} />
      {known.length >= 3 && <polygon className="mini-radar__shape" points={points(known)} />}
    </svg>
  )
}

// An axis label around the chart, anchored on the side facing out, as a
// button that opens the axis's tip.
function AxisLabel({ axis, index, count }: { axis: RadarAxis; index: number; count: number }) {
  const { props, open, tip } = useTip(axis.tip)
  const [x, y] = at(index, count, LABEL_AT)
  const cos = Math.cos(angle(index, count))
  const sin = Math.sin(angle(index, count))
  const side = cos > 0.3 ? 'start' : cos < -0.3 ? 'end' : 'center'
  // Where its box meets the point, as a share of its size: the side facing
  // the chart. Only the labels near the top and the bottom grow away from
  // it; the others center on their point.
  const anchorX = side === 'start' ? 0 : side === 'end' ? -1 : -0.5
  const anchorY = sin > 0.6 ? 0 : sin < -0.6 ? -1 : -0.5
  const left = ((x + WIDTH / 2) / WIDTH) * 100
  // Never past the radar's edge: the width left on the side it grows to,
  // from its point to the edge of the radar (the container: 100cqw), which
  // the chart sits centered in — wider than the chart on the card.
  const toRight = `calc(50cqw + ${(50 - left).toFixed(2)}%)`
  const toLeft = `calc(50cqw + ${(left - 50).toFixed(2)}%)`
  const room = side === 'start' ? toRight : side === 'end' ? toLeft : `calc(2 * min(${toLeft}, ${toRight}))`
  const style = {
    left: `${left}%`,
    top: `${((y + HEIGHT / 2) / HEIGHT) * 100}%`,
    maxWidth: room,
    '--anchor-x': `${anchorX * 100}%`,
    '--anchor-y': `${anchorY * 100}%`,
  } as CSSProperties
  return (
    <>
      <button
        {...props}
        className="radar__label"
        data-side={side}
        data-anchor-x={anchorX}
        data-anchor-y={anchorY}
        data-open={open || undefined}
        style={style}
        aria-label={axis.readout}
      >
        {axis.label}
      </button>
      {tip}
    </>
  )
}
