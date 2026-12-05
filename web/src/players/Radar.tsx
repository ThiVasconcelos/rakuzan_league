import { type CSSProperties, useLayoutEffect, useRef, useState } from 'react'

// Port of the design manual's radar (design-manual/manual.js). Axes run
// 0–100; series 1 has circle markers, series 2 squares, so identity never
// rests on color alone. A null value is "not enough data": the axis sits at
// the center with no marker. Each axis is a focus stop named with its
// values, as its tooltip shows them; the sr-only table carries them too.

export interface RadarSeries {
  name: string
  values: (number | null)[]
}

interface Props {
  axes: string[]
  series: RadarSeries[]
  shown: boolean // the series grow from the center once shown
  caption: string // the sr-only table's caption
  heading: string // the sr-only table's first column
  empty: string // a value with not enough data, in the tooltip and table
}

const RADIUS = 90
const RINGS = [0.25, 0.5, 0.75, 1]
const SERIES_COLORS = ['--color-series-1', '--color-series-2']

export function Radar({ axes, series, shown, caption, heading, empty }: Props) {
  const box = useRef<HTMLDivElement>(null)
  const tooltip = useRef<HTMLDivElement>(null)
  const labels = useRef<(SVGTextElement | null)[]>([])
  const [active, setActive] = useState<number | null>(null)

  const angle = (i: number) => -Math.PI / 2 + (i * 2 * Math.PI) / axes.length
  const at = (i: number, scale: number) => [Math.cos(angle(i)) * RADIUS * scale, Math.sin(angle(i)) * RADIUS * scale]
  const polygon = (scales: number[]) => scales.map((s, i) => at(i, s).map((n) => n.toFixed(1)).join(',')).join(' ')
  const value = (v: number | null) => (v === null ? empty : String(v))
  const readings = (i: number) => series.map((s) => `${s.name} ${value(s.values[i])}`)

  // Centered on the label, clamped inside the chart so the card never clips it.
  useLayoutEffect(() => {
    const label = active === null ? null : labels.current[active]
    if (!label || !box.current || !tooltip.current) return
    const boxRect = box.current.getBoundingClientRect()
    const labelRect = label.getBoundingClientRect()
    const half = tooltip.current.offsetWidth / 2
    const center = labelRect.left + labelRect.width / 2 - boxRect.left
    tooltip.current.style.left = `${Math.min(Math.max(center, half), boxRect.width - half)}px`
    tooltip.current.style.top = `${labelRect.top - boxRect.top}px`
  }, [active])

  return (
    <div className="radar" ref={box} data-shown={shown || undefined}>
      {series.length > 0 && (
        <ul className="legend">
          {series.map((s, i) => (
            <li
              key={s.name}
              className={i === 1 ? 'legend__item legend__item--square' : 'legend__item'}
              style={{ '--series': `var(${SERIES_COLORS[i]})` } as CSSProperties}
            >
              {s.name}
            </li>
          ))}
        </ul>
      )}
      <svg viewBox="-160 -120 320 240" role="group">
        {RINGS.map((ring) => (
          <polygon key={ring} className="radar__grid" points={polygon(axes.map(() => ring))} />
        ))}
        {axes.map((name, i) => {
          const [x, y] = at(i, 1)
          const [lx, ly] = at(i, 1.16)
          const cos = Math.cos(angle(i))
          const sin = Math.sin(angle(i))
          return (
            <g
              key={name}
              className={active === i ? 'radar__axis is-active' : 'radar__axis'}
              tabIndex={0}
              role="img"
              aria-label={[name, ...readings(i)].join(', ')}
              onPointerEnter={() => setActive(i)}
              onPointerLeave={() => setActive(null)}
              onFocus={() => setActive(i)}
              onBlur={() => setActive(null)}
            >
              <line className="radar__grid" x1={0} y1={0} x2={x} y2={y} />
              <line className="radar__hit" x1={0} y1={0} x2={x} y2={y} />
              <text
                ref={(el) => {
                  labels.current[i] = el
                }}
                className="radar__axis-label"
                x={lx.toFixed(1)}
                y={ly.toFixed(1)}
                textAnchor={cos > 0.3 ? 'start' : cos < -0.3 ? 'end' : 'middle'}
                dominantBaseline={sin < -0.5 ? 'auto' : sin > 0.5 ? 'hanging' : 'middle'}
              >
                {name}
              </text>
            </g>
          )
        })}
        {series.map((s, i) => (
          <g
            key={s.name}
            className="radar__series"
            style={{ '--i': i, '--series': `var(${SERIES_COLORS[i]})` } as CSSProperties}
          >
            <polygon className="radar__area" points={polygon(s.values.map((v) => (v ?? 0) / 100))} />
            {s.values.map((v, axis) => {
              if (v === null) return null
              const [x, y] = at(axis, v / 100)
              return i === 0 ? (
                <circle key={axis} className="radar__point" cx={x.toFixed(1)} cy={y.toFixed(1)} r={4} />
              ) : (
                <rect
                  key={axis}
                  className="radar__point"
                  x={(x - 4).toFixed(1)}
                  y={(y - 4).toFixed(1)}
                  width={8}
                  height={8}
                />
              )
            })}
          </g>
        ))}
      </svg>
      {active !== null && (
        <div className="radar__tooltip" ref={tooltip} aria-hidden="true">
          {`${axes[active]}\n${readings(active).join(' · ')}`}
        </div>
      )}
      <table className="sr-only">
        <caption>{caption}</caption>
        <thead>
          <tr>
            <th scope="col">{heading}</th>
            {series.map((s) => (
              <th key={s.name} scope="col">
                {s.name}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {axes.map((name, i) => (
            <tr key={name}>
              <th scope="row">{name}</th>
              {series.map((s) => (
                <td key={s.name}>{value(s.values[i])}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
