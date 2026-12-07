import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'

// Touch controls for the match on a phone (docs/arena.md, Controls):
// a move stick on the left, an aim stick on the right that charges while
// held and throws on release (pulls when the hand is empty), a dash
// button, and two small sticks for the special and the slash that aim
// while dragged and fire on release (the user, 2026-12-07: "precisamos
// mirar o ult e o corte"); a tap fires the way the player already faces. The sticks are
// plain pointer handlers: the values land in the refs the input loop reads.

const RADIUS = 56 // px: the big sticks' full throw
const SMALL = 20 // px: the Q and slash sticks' throw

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

const place = (knob: HTMLSpanElement | null, v: [number, number], radius: number) => {
  if (knob) knob.style.transform = `translate(${v[0] * radius}px, ${-v[1] * radius}px)`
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
  radius = RADIUS,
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
      const v = stickVector(el, e, radius)
      place(knob.current, v, radius)
      latest.current.move(...v)
    }
    const drag = (e: PointerEvent) => {
      if (pointer !== e.pointerId) return
      const v = stickVector(el, e, radius)
      place(knob.current, v, radius)
      latest.current.move(...v)
    }
    const release = (e: PointerEvent) => {
      if (pointer !== e.pointerId) return
      pointer = null
      place(knob.current, [0, 0], radius)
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
  }, [zone, knob, radius])
}

function stickVector(zone: HTMLElement, event: PointerEvent, radius: number): [number, number] {
  const rect = zone.getBoundingClientRect()
  const dx = event.clientX - (rect.left + rect.width / 2)
  const dy = event.clientY - (rect.top + rect.height / 2)
  const d = Math.hypot(dx, dy)
  if (d < 6) return [0, 0] // a tap: no direction (the aim stays)
  const k = d > radius ? radius / d : 1
  // Up on the screen is up in the arena.
  return [(dx * k) / radius, (-dy * k) / radius]
}

export function TouchControls({ onMove, onAimStart, onAim, onAimEnd, onDash, onSlash, onSpecial }: TouchHandlers) {
  const { t } = useTranslation('arena')
  const moveZone = useRef<HTMLDivElement>(null)
  const aimZone = useRef<HTMLDivElement>(null)
  const moveKnob = useRef<HTMLSpanElement>(null)
  const aimKnob = useRef<HTMLSpanElement>(null)
  const specialZone = useRef<HTMLDivElement>(null)
  const specialKnob = useRef<HTMLSpanElement>(null)
  const slashZone = useRef<HTMLDivElement>(null)
  const slashKnob = useRef<HTMLSpanElement>(null)
  useStick(moveZone, moveKnob, () => {}, onMove, () => onMove(0, 0))
  useStick(aimZone, aimKnob, onAimStart, onAim, onAimEnd)
  // The small sticks aim too; the special or the slash goes on release.
  useStick(specialZone, specialKnob, () => {}, onAim, onSpecial, SMALL)
  useStick(slashZone, slashKnob, () => {}, onAim, onSlash, SMALL)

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
        <div ref={specialZone} className="arena__touch-btn" role="img" aria-label={t('touch.specialAim')}>
          <span ref={specialKnob} className="arena__touch-knob">
            {t('touch.special')}
          </span>
        </div>
        <div ref={slashZone} className="arena__touch-btn" role="img" aria-label={t('touch.slashAim')}>
          <span ref={slashKnob} className="arena__touch-knob">
            {t('touch.slash')}
          </span>
        </div>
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
