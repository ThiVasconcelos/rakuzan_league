import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import type { Anchors, View } from './api'
import { useTip } from './useTip'

// Reference bars (design-manual → Role views). Decorative: the text beside
// them carries every number.

// Where a value sits on a scale, as a CSS length.
const share = (value: number, low: number, high: number) =>
  `${(Math.min(Math.max((value - low) / (high - low || 1), 0), 1) * 100).toFixed(1)}%`

// The value as a fill from 0 and the reference as a tick, on one scale up
// to 1.25 × the larger of the two: the fill ends left of the tick when the
// value is under the reference. A negative value draws no fill.
export function RefBar({ value, reference }: { value: number; reference: number }) {
  const top = Math.max(value, reference, 0) * 1.25
  return (
    <span
      className="ref-bar"
      aria-hidden="true"
      style={{ '--value': share(value, 0, top), '--at': share(reference, 0, top) } as CSSProperties}
    >
      <span className="ref-bar__fill" />
      <span className="ref-bar__tick" />
    </span>
  )
}

const ANCHORS = ['floor', 'typical', 'excellence'] as const

// A radar metric on a number line: the floor, typical and excellence knots
// as ticks and the value as the series' marker, from the smallest to the
// largest of the four.
export function AnchorLine({ value, anchors, view }: { value: number; anchors: Anchors; view: View }) {
  const all = [value, ...ANCHORS.map((a) => anchors[a])]
  const low = Math.min(...all)
  const high = Math.max(...all)
  return (
    <span className="ref-bar ref-bar--line" aria-hidden="true">
      {ANCHORS.map((a) => (
        <span key={a} className="ref-bar__tick" data-anchor={a} style={{ '--at': share(anchors[a], low, high) } as CSSProperties} />
      ))}
      <span className="ref-bar__mark" data-series={view} style={{ '--at': share(value, low, high) } as CSSProperties} />
    </span>
  )
}

// The low-sample glyph: the radar's hollow marker as a button whose tip
// says how few games the number rests on.
export function SampleGlyph({ games }: { games: number }) {
  const { t } = useTranslation('players')
  const { props, open, tip } = useTip(t('sample.tip', { count: games }))
  return (
    <>
      <button {...props} className="sample" aria-label={t('sample.label')} data-open={open || undefined} />
      {tip}
    </>
  )
}
