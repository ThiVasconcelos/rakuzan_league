import { type CSSProperties, type PointerEvent, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { hideOnError } from '../art'
import { formatNumber } from '../format'
import type { MapPoint, Timeline as TimelineData, View } from './api'
import { riftMap } from './card'
import { InfoTip } from './InfoTip'

// The details panel's timeline block (design-manual → Details panel,
// Timeline): the gold curve, the lane differences at 10 and 15 and the kill
// / death map, from the games with a Riot timeline. Marks wear the view's
// series color; text wears text tokens.

const SERIES_COLOR: Record<View, string> = { ranked: '--color-series-1', league: '--color-series-2' }

export function TimelineBlock({ timeline, view }: { timeline: TimelineData; view: View }) {
  const { t, i18n } = useTranslation('players')
  const style = { '--series': `var(${SERIES_COLOR[view]})` } as CSSProperties
  return (
    <div className="timeline-block" style={style}>
      {timeline.goldAt.length > 0 && <GoldChart points={timeline.goldAt} view={view} />}
      {timeline.laneDiff.length > 0 && <LaneDiff rows={timeline.laneDiff} />}
      {timeline.earlyTakedowns !== null && (
        <p className="timeline-block__line">
          {t('timeline.earlyTakedowns', { value: formatNumber(timeline.earlyTakedowns, i18n.language, { maximumFractionDigits: 1 }) })}
          <InfoTip label={t('timeline.earlyTakedownsName')}>{t('timeline.earlyTakedownsTip')}</InfoTip>
        </p>
      )}
      <RiftMap points={timeline.points} />
    </div>
  )
}

// SVG units of the gold chart; the plot sits inside the margins.
const CHART = { width: 320, height: 168, left: 40, right: 16, top: 16, bottom: 22 }

// A chart tooltip above its point, kept inside the plot: it hangs right of
// a point near the left edge and left of one near the right edge.
function tooltipAt(x: number, y: number): CSSProperties {
  const anchor = x < 0.25 ? '0%' : x > 0.75 ? '-100%' : '-50%'
  return { left: `${x * 100}%`, top: `${y * 100}%`, '--anchor-x': anchor } as CSSProperties
}

// A round axis top: 1, 2 or 5 times a power of ten, at or above max.
function niceTop(max: number): number {
  if (max <= 0) return 1
  const step = 10 ** Math.floor(Math.log10(max))
  return [1, 2, 2.5, 5, 10].map((m) => m * step).find((v) => v >= max) ?? 10 * step
}

function GoldChart({ points, view }: { points: TimelineData['goldAt']; view: View }) {
  const { t, i18n } = useTranslation('players')
  const [active, setActive] = useState<number | null>(null)
  const titleId = useId()
  const top = niceTop(Math.max(...points.map((p) => p.value)))
  const first = points[0].minute
  const last = points[points.length - 1].minute
  const plotW = CHART.width - CHART.left - CHART.right
  const plotH = CHART.height - CHART.top - CHART.bottom
  const x = (minute: number) => CHART.left + (last === first ? plotW / 2 : ((minute - first) / (last - first)) * plotW)
  const y = (value: number) => CHART.top + plotH - (value / top) * plotH
  const gold = (v: number) => formatNumber(v, i18n.language, { notation: 'compact', maximumFractionDigits: 1 })
  const line = points.map((p) => `${x(p.minute).toFixed(1)},${y(p.value).toFixed(1)}`).join(' ')
  const area = `${x(first).toFixed(1)},${y(0)} ${line} ${x(last).toFixed(1)},${y(0)}`
  const end = points[points.length - 1]
  const shown = active === null ? null : points[active]

  // The point nearest the pointer, across the whole plot's height.
  const onMove = (event: PointerEvent<SVGSVGElement>) => {
    const box = event.currentTarget.getBoundingClientRect()
    const at = ((event.clientX - box.left) / box.width) * CHART.width
    let best = 0
    points.forEach((p, i) => {
      if (Math.abs(x(p.minute) - at) < Math.abs(x(points[best].minute) - at)) best = i
    })
    setActive(best)
  }

  return (
    <figure className="chart" aria-labelledby={titleId}>
      <figcaption className="chart__title" id={titleId}>
        {t('timeline.gold')}
        <InfoTip label={t('timeline.gold')}>{t('timeline.goldTip')}</InfoTip>
      </figcaption>
      <div className="chart__plot">
        <svg viewBox={`0 0 ${CHART.width} ${CHART.height}`} aria-hidden="true" onPointerMove={onMove} onPointerLeave={() => setActive(null)}>
          {[0, top / 2, top].map((v) => (
            <g key={v}>
              <line className="chart__grid" x1={CHART.left} x2={CHART.width - CHART.right} y1={y(v)} y2={y(v)} />
              <text className="chart__tick" x={CHART.left - 6} y={y(v)} textAnchor="end" dominantBaseline="middle">
                {gold(v)}
              </text>
            </g>
          ))}
          {points.map((p) => (
            <text key={p.minute} className="chart__tick" x={x(p.minute)} y={CHART.height - 4} textAnchor="middle">
              {t('timeline.minute', { minute: p.minute })}
            </text>
          ))}
          {shown && <line className="chart__cursor" x1={x(shown.minute)} x2={x(shown.minute)} y1={CHART.top} y2={y(0)} />}
          <polygon className="chart__area" points={area} />
          <polyline className="chart__line" points={line} />
          {points.map((p) =>
            view === 'ranked' ? (
              <circle key={p.minute} className="chart__point" cx={x(p.minute)} cy={y(p.value)} r={4} />
            ) : (
              <rect key={p.minute} className="chart__point" x={x(p.minute) - 4} y={y(p.value) - 4} width={8} height={8} />
            ),
          )}
          <text className="chart__label" x={x(end.minute)} y={y(end.value) - 10} textAnchor="end">
            {gold(end.value)}
          </text>
        </svg>
        {shown && (
          <div
            className="chart__tooltip"
            aria-hidden="true"
            style={tooltipAt(x(shown.minute) / CHART.width, y(shown.value) / CHART.height)}
          >
            {t('timeline.goldAt', { minute: shown.minute, value: formatNumber(shown.value, i18n.language), count: shown.games })}
          </div>
        )}
      </div>
      <div className="sr-only">
        <table>
          <caption>{t('timeline.gold')}</caption>
          <thead>
            <tr>
              <th scope="col">{t('timeline.minuteHead')}</th>
              <th scope="col">{t('timeline.goldHead')}</th>
            </tr>
          </thead>
          <tbody>
            {points.map((p) => (
              <tr key={p.minute}>
                <th scope="row">{t('timeline.minute', { minute: p.minute })}</th>
                <td>{formatNumber(p.value, i18n.language)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </figure>
  )
}

const DIFFS = ['gold', 'cs', 'xp', 'level'] as const
// The smallest scale a row's bars use, so a tiny difference stays a small bar.
const DIFF_SCALE: Record<(typeof DIFFS)[number], number> = { gold: 500, cs: 10, xp: 400, level: 1 }

// You minus your lane opponent at 10 and 15: a signed number and a bar from
// the middle, the same color either way (no shaming).
function LaneDiff({ rows }: { rows: TimelineData['laneDiff'] }) {
  const { t, i18n } = useTranslation('players')
  const titleId = useId()
  return (
    <figure className="chart" aria-labelledby={titleId}>
      <figcaption className="chart__title" id={titleId}>
        {t('timeline.lane')}
        <InfoTip label={t('timeline.lane')}>{t('timeline.laneTip')}</InfoTip>
      </figcaption>
      <table className="lane-diff">
        <thead>
          <tr>
            <td />
            {rows.map((r) => (
              <th key={r.minute} scope="col">
                {t('timeline.atMinute', { minute: r.minute })}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {DIFFS.map((key) => {
            const scale = Math.max(DIFF_SCALE[key], ...rows.map((r) => Math.abs(r[key] ?? 0)))
            return (
              <tr key={key}>
                <th scope="row">{t(`timeline.diff.${key}`)}</th>
                {rows.map((r) => {
                  const v = r[key]
                  const share = v === null ? 0 : Math.abs(v) / scale
                  return (
                    <td key={r.minute}>
                      <span className="lane-diff__value">
                        {v === null
                          ? t('stat.missing')
                          : formatNumber(v, i18n.language, { signDisplay: 'exceptZero', maximumFractionDigits: key === 'level' ? 1 : 0 })}
                      </span>
                      <span className="lane-diff__track" aria-hidden="true">
                        {v !== null && v !== 0 && (
                          <span className="lane-diff__bar" data-sign={v > 0 ? 'up' : 'down'} style={{ '--share': share } as CSSProperties} />
                        )}
                      </span>
                    </td>
                  )
                })}
              </tr>
            )
          })}
        </tbody>
      </table>
    </figure>
  )
}

const KINDS = ['kills', 'deaths', 'assists'] as const
// The heat map's grid, cells per side of the minimap.
const HEAT_CELLS = 24
type Kind = (typeof KINDS)[number]

// Summoner's Rift zones in image space (x right, y down; blue base bottom
// left), for the map's text alternative. u, v: x and y with v up.
const ZONES = ['blueBase', 'redBase', 'top', 'mid', 'bot', 'river', 'blueJungle', 'redJungle'] as const
type Zone = (typeof ZONES)[number]

function zoneOf(x: number, y: number): Zone {
  const u = x
  const v = 1 - y
  if (Math.hypot(u, v) < 0.34) return 'blueBase'
  if (Math.hypot(1 - u, 1 - v) < 0.34) return 'redBase'
  if (u < 0.15 || v > 0.85) return 'top'
  if (v < 0.15 || u > 0.85) return 'bot'
  if (Math.abs(u - v) < 0.07) return 'mid'
  if (Math.abs(u + v - 1) < 0.08) return 'river'
  return u + v < 1 ? 'blueJungle' : 'redJungle'
}

// Where the player killed, died and assisted, on the minimap: our own marks
// over Data Dragon's map11.png (a circle, a cross, a ring), each kind
// toggled from the legend, a minute range narrowing all of them
// (docs/players.md, Stats views — item 11); a table counts them by zone.
function RiftMap({ points: all }: { points: TimelineData['points'] }) {
  const { t } = useTranslation('players')
  const titleId = useId()
  const rangeId = useId()
  const [hidden, setHidden] = useState<Kind[]>([])
  const last = Math.max(1, ...KINDS.flatMap((k) => all[k].map(([, , minute]) => Math.ceil(minute))))
  const [range, setRange] = useState<[number, number]>([0, last])
  const [from, to] = [Math.min(range[0], last), Math.min(range[1], last)]
  const points = Object.fromEntries(KINDS.map((k) => [k, all[k].filter(([, , minute]) => minute >= from && minute <= to)])) as TimelineData['points']
  const counts = ZONES.map((zone) => ({
    zone,
    ...(Object.fromEntries(KINDS.map((k) => [k, points[k].filter(([x, y]) => zoneOf(x, y) === zone).length])) as Record<Kind, number>),
  })).filter((row) => KINDS.some((k) => row[k] > 0))
  const total = KINDS.reduce((n, k) => n + all[k].length, 0)
  const shown = KINDS.reduce((n, k) => n + points[k].length, 0)
  // The two ends never cross: moving one past the other drags it along.
  const setFrom = (v: number) => setRange([v, Math.max(v, to)])
  const setTo = (v: number) => setRange([Math.min(from, v), v])
  // The heat map (the user, 2026-12-06): the marks become cells of a
  // HEAT_CELLS² grid, each kind in its color, its opacity the cell's share
  // of the densest cell among the kinds shown; a blur softens the grid.
  const [heat, setHeat] = useState(false)
  const visible = KINDS.filter((k) => !hidden.includes(k))
  const cells = (kind: Kind) => {
    const grid = new Map<number, number>()
    for (const [x, y] of points[kind]) {
      const cell = Math.min(HEAT_CELLS - 1, Math.floor(y * HEAT_CELLS)) * HEAT_CELLS + Math.min(HEAT_CELLS - 1, Math.floor(x * HEAT_CELLS))
      grid.set(cell, (grid.get(cell) ?? 0) + 1)
    }
    return grid
  }
  const grids = Object.fromEntries(visible.map((k) => [k, cells(k)])) as Partial<Record<Kind, Map<number, number>>>
  const densest = Math.max(1, ...visible.flatMap((k) => [...(grids[k]?.values() ?? [])]))

  const mark = (kind: Kind, [x, y]: MapPoint, i: number) => {
    const cx = x * 100
    const cy = y * 100
    if (kind === 'deaths') {
      const cross = `M${cx - 1.4} ${cy - 1.4}l2.8 2.8m0 -2.8l-2.8 2.8`
      return (
        <g key={i}>
          <path className="rift-map__halo" d={cross} />
          <path className="rift-map__death" d={cross} />
        </g>
      )
    }
    return <circle key={i} className={kind === 'kills' ? 'rift-map__kill' : 'rift-map__assist'} cx={cx} cy={cy} r={kind === 'kills' ? 1.5 : 1.2} />
  }

  return (
    <figure className="chart rift-map" aria-labelledby={titleId}>
      <figcaption className="chart__title" id={titleId}>
        {t('timeline.map')}
        <InfoTip label={t('timeline.map')}>{t('timeline.mapTip')}</InfoTip>
      </figcaption>
      {total === 0 ? (
        <p className="timeline-block__line">{t('timeline.noPoints')}</p>
      ) : (
        <div className="rift-map__layout">
          <div className="rift-map__frame">
            <img src={riftMap()} alt="" loading="lazy" onError={hideOnError} />
            <svg viewBox="0 0 100 100" aria-hidden="true">
              <defs>
                <filter id={`${rangeId}blur`} x="-10%" y="-10%" width="120%" height="120%">
                  <feGaussianBlur stdDeviation="2" />
                </filter>
              </defs>
              {heat
                ? visible.map((k) => (
                    <g key={k} className={`rift-map__heat rift-map__heat--${k}`} filter={`url(#${rangeId}blur)`}>
                      {[...(grids[k] ?? [])].map(([cell, n]) => (
                        <rect
                          key={cell}
                          x={(cell % HEAT_CELLS) * (100 / HEAT_CELLS)}
                          y={Math.floor(cell / HEAT_CELLS) * (100 / HEAT_CELLS)}
                          width={100 / HEAT_CELLS}
                          height={100 / HEAT_CELLS}
                          fillOpacity={0.3 + (0.7 * n) / densest}
                        />
                      ))}
                    </g>
                  ))
                : visible.map((k) => <g key={k}>{points[k].map((p, i) => mark(k, p, i))}</g>)}
            </svg>
          </div>
          <div className="rift-map__side">
            <div className="rift-map__range" role="group" aria-labelledby={`${rangeId}label`}>
              <span className="rift-map__range-label" id={`${rangeId}label`}>
                {t('timeline.range.label')}
              </span>
              <label>
                <span>{t('timeline.range.from')}</span>
                <input type="range" min={0} max={last} step={1} value={from} onChange={(e) => setFrom(Number(e.target.value))} />
                <output>{from}</output>
              </label>
              <label>
                <span>{t('timeline.range.to')}</span>
                <input type="range" min={0} max={last} step={1} value={to} onChange={(e) => setTo(Number(e.target.value))} />
                <output>{to}</output>
              </label>
              <p className="rift-map__range-shown" aria-live="polite">
                {t('timeline.range.shown', { from, to, count: shown })}
              </p>
            </div>
            <label className="rift-map__heat-switch">
              <input type="checkbox" checked={heat} onChange={(e) => setHeat(e.target.checked)} />
              <span>{t('timeline.heat')}</span>
            </label>
            <div className="rift-map__keys" role="group" aria-label={t('timeline.mapShow')}>
              {KINDS.map((k) => (
                <button
                  key={k}
                  type="button"
                  className={`rift-map__key rift-map__key--${k}`}
                  aria-pressed={!hidden.includes(k)}
                  onClick={() => setHidden(hidden.includes(k) ? hidden.filter((h) => h !== k) : [...hidden, k])}
                >
                  {t(`timeline.kind.${k}`, { count: points[k].length })}
                </button>
              ))}
            </div>
            <table className="table rift-map__zones">
              <caption>{t('timeline.zones')}</caption>
              <thead>
                <tr>
                  <th scope="col">{t('timeline.zone')}</th>
                  {KINDS.map((k) => (
                    <th key={k} scope="col">
                      {t(`timeline.kindHead.${k}`)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {counts.map((row) => (
                  <tr key={row.zone}>
                    <th scope="row">{t(`timeline.zoneName.${row.zone}`)}</th>
                    {KINDS.map((k) => (
                      <td key={k}>{row[k]}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </figure>
  )
}
