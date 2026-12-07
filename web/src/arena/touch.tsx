import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'

// Touch controls for the match on a phone (docs/arena.md, Controls):
// a move stick on the left, an aim stick on the right that charges while
// held and throws on release (pulls when the hand is empty), and three
// buttons — dash, slash, special — above the aim stick. The sticks are
// plain pointer handlers: the values land in the refs the input loop reads.

const RADIUS = 56 // px: the stick's full throw

export interface TouchHandlers {
  // The move vector, −1..1 each way.
  onMove: (x: number, y: number) => void
  // The aim stick: held (aiming), its vector in arena space (x right, y up), and released.
  onAimStart: () => void
  onAim: (x: number, y: number) => void
  onAimEnd: () => void
  onDash: () => void
  onSlash: () => void
  onSpecial: () => void
}

const place = (knob: HTMLSpanElement | null, v: [number, number]) => {
  if (knob) knob.style.transform = `translate(${v[0] * RADIUS}px, ${-v[1] * RADIUS}px)`
}

// Each stick follows its own pointer (captured on the zone), so both work
// at once; the listeners are attached in an effect, non-passive, so the
// page never scrolls under a finger.
function useStick(
  zone: React.RefObject<HTMLDivElement | null>,
  knob: React.RefObject<HTMLSpanElement | null>,
  start: () => void,
  move: (x: number, y: number) => void,
  end: () => void,
) {
  const latest = useRef({ start, move, end })
  useEffect(() => {
    latest.current = { start, move, end }
  })
  useEffect(() => {
    const el = zone.current
    if (!el) return
    let pointer: number | null = null
    const down = (e: PointerEvent) => {
      e.preventDefault()
      e.stopPropagation()
      if (pointer !== null) return
      pointer = e.pointerId
      el.setPointerCapture(e.pointerId)
      latest.current.start()
      const v = stickVector(el, e)
      place(knob.current, v)
      latest.current.move(...v)
    }
    const drag = (e: PointerEvent) => {
      if (pointer !== e.pointerId) return
      const v = stickVector(el, e)
      place(knob.current, v)
      latest.current.move(...v)
    }
    const release = (e: PointerEvent) => {
      if (pointer !== e.pointerId) return
      pointer = null
      place(knob.current, [0, 0])
      latest.current.end()
    }
    el.addEventListener('pointerdown', down)
    el.addEventListener('pointermove', drag)
    el.addEventListener('pointerup', release)
    el.addEventListener('pointercancel', release)
    return () => {
      el.removeEventListener('pointerdown', down)
      el.removeEventListener('pointermove', drag)
      el.removeEventListener('pointerup', release)
      el.removeEventListener('pointercancel', release)
    }
  }, [zone, knob])
}

function stickVector(zone: HTMLElement, event: PointerEvent): [number, number] {
  const rect = zone.getBoundingClientRect()
  const dx = event.clientX - (rect.left + rect.width / 2)
  const dy = event.clientY - (rect.top + rect.height / 2)
  const d = Math.hypot(dx, dy)
  const k = d > RADIUS ? RADIUS / d : 1
  // Up on the screen is up in the arena.
  return [(dx * k) / RADIUS, (-dy * k) / RADIUS]
}

export function TouchControls({ onMove, onAimStart, onAim, onAimEnd, onDash, onSlash, onSpecial }: TouchHandlers) {
  const { t } = useTranslation('arena')
  const moveZone = useRef<HTMLDivElement>(null)
  const aimZone = useRef<HTMLDivElement>(null)
  const moveKnob = useRef<HTMLSpanElement>(null)
  const aimKnob = useRef<HTMLSpanElement>(null)
  useStick(moveZone, moveKnob, () => {}, onMove, () => onMove(0, 0))
  useStick(aimZone, aimKnob, onAimStart, onAim, onAimEnd)

  const press = (fn: () => void) => ({
    onPointerDown: (e: React.PointerEvent) => {
      e.preventDefault()
      e.stopPropagation()
      fn()
    },
  })
  return (
    <div className="arena__touch" aria-label={t('touch.label')}>
      <div ref={moveZone} className="arena__stick arena__stick--move" role="img" aria-label={t('touch.move')}>
        <span ref={moveKnob} className="arena__knob" />
      </div>
      <div className="arena__touch-buttons">
        <button type="button" className="arena__touch-btn" {...press(onSpecial)}>
          {t('touch.special')}
        </button>
        <button type="button" className="arena__touch-btn" {...press(onSlash)}>
          {t('touch.slash')}
        </button>
        <button type="button" className="arena__touch-btn arena__touch-btn--dash" {...press(onDash)}>
          {t('touch.dash')}
        </button>
      </div>
      <div ref={aimZone} className="arena__stick arena__stick--aim" role="img" aria-label={t('touch.aim')}>
        <span ref={aimKnob} className="arena__knob" />
      </div>
    </div>
  )
}
