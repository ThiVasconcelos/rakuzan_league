import {
  type ButtonHTMLAttributes,
  type ReactNode,
  type RefObject,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { createPortal } from 'react-dom'

// The info tooltip's behavior (design-manual → Info tooltip): opens on hover
// and keyboard focus, toggles on tap, closes on Esc, a tap elsewhere or
// blur; one open at a time. The tip lives under <body> (or the open dialog,
// whose top layer would hide it otherwise), so a card's 3D transform or
// overflow never clips it, and it is always in the DOM for
// aria-describedby.

// The tip that is open now, closed when another one opens.
let closeOpen: (() => void) | undefined

// From the trigger to the tip and back, the pointer may cross the gap.
const HOVER_GRACE_MS = 120
// Space kept between the tip, what it explains and the viewport's edges.
const GAP_PX = 6
const EDGE_PX = 8

export interface TipOptions {
  // What the tip must never cover: the number it explains with its label.
  // Default: the trigger.
  avoid?: RefObject<HTMLElement | null>
  prefer?: 'above' | 'below'
}

// A trigger's props and its tip, for any button: the "i" below, or a label
// that is itself the trigger (the radar's axes).
export function useTip(content: ReactNode, { avoid, prefer = 'below' }: TipOptions = {}) {
  const id = useId()
  const trigger = useRef<HTMLButtonElement>(null)
  const tip = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [host, setHost] = useState<HTMLElement | null>(null)
  const pointer = useRef('')
  const leaving = useRef<ReturnType<typeof setTimeout>>(undefined)

  const hide = useCallback(() => {
    clearTimeout(leaving.current)
    setOpen(false)
  }, [])
  const show = useCallback(() => {
    clearTimeout(leaving.current)
    if (closeOpen !== hide) closeOpen?.()
    closeOpen = hide
    setOpen(true)
  }, [hide])
  const leave = () => {
    clearTimeout(leaving.current)
    leaving.current = setTimeout(hide, HOVER_GRACE_MS)
  }

  useEffect(() => {
    setHost(trigger.current?.closest('dialog') ?? document.body)
    return () => {
      clearTimeout(leaving.current)
      if (closeOpen === hide) closeOpen = undefined
    }
  }, [hide])

  // Placed below (or above) what it explains, flipped when the viewport has
  // no room there, centered on the trigger and clamped inside the viewport.
  const place = useCallback(() => {
    const button = trigger.current
    const box = tip.current
    if (!button || !box) return
    const keep = (avoid?.current ?? button).getBoundingClientRect()
    const at = button.getBoundingClientRect()
    const width = box.offsetWidth
    const height = box.offsetHeight
    const viewWidth = document.documentElement.clientWidth
    const viewHeight = window.innerHeight
    const below = keep.bottom + GAP_PX
    const above = keep.top - GAP_PX - height
    const fitsBelow = below + height <= viewHeight - EDGE_PX
    const fitsAbove = above >= EDGE_PX
    let top: number
    if (prefer === 'above') top = fitsAbove || !fitsBelow ? above : below
    else top = fitsBelow || !fitsAbove ? below : above
    if (!fitsAbove && !fitsBelow) top = viewHeight - keep.bottom > keep.top ? below : above
    top = Math.min(Math.max(top, EDGE_PX), viewHeight - height - EDGE_PX)
    const left = Math.min(Math.max(at.left + at.width / 2 - width / 2, EDGE_PX), viewWidth - width - EDGE_PX)
    box.style.translate = `${Math.round(left)}px ${Math.round(top)}px`
  }, [avoid, prefer])

  useLayoutEffect(() => {
    if (open) place()
  }, [open, place])

  useEffect(() => {
    if (!open) return
    let frame = 0
    const follow = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(place)
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      event.preventDefault() // the tip closes, not the dialog around it
      hide()
    }
    const onDown = (event: PointerEvent) => {
      const target = event.target as Node
      if (!trigger.current?.contains(target) && !tip.current?.contains(target)) hide()
    }
    window.addEventListener('scroll', follow, true)
    window.addEventListener('resize', follow)
    document.addEventListener('keydown', onKey, true)
    document.addEventListener('pointerdown', onDown, true)
    return () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('scroll', follow, true)
      window.removeEventListener('resize', follow)
      document.removeEventListener('keydown', onKey, true)
      document.removeEventListener('pointerdown', onDown, true)
    }
  }, [open, place, hide])

  const props = {
    ref: trigger,
    type: 'button',
    'aria-describedby': id,
    onPointerDown: (event) => {
      pointer.current = event.pointerType
    },
    onPointerEnter: (event) => {
      if (event.pointerType === 'mouse') show()
    },
    onPointerLeave: (event) => {
      if (event.pointerType === 'mouse') leave()
    },
    // Keyboard focus opens it; a tap's focus waits for the tap's click.
    onFocus: (event) => {
      if (event.currentTarget.matches(':focus-visible')) show()
    },
    onBlur: hide,
    onClick: () => {
      const tapped = pointer.current === 'touch' || pointer.current === 'pen' || pointer.current === ''
      pointer.current = ''
      if (tapped && open) hide()
      else show()
    },
  } satisfies ButtonHTMLAttributes<HTMLButtonElement> & { ref: RefObject<HTMLButtonElement | null> }

  const element =
    host &&
    createPortal(
      <div
        ref={tip}
        id={id}
        role="tooltip"
        className="info-tip"
        hidden={!open}
        onPointerEnter={() => clearTimeout(leaving.current)}
        onPointerLeave={(event) => event.pointerType === 'mouse' && leave()}
      >
        {content}
      </div>,
      host,
    )

  return { props, open, tip: element }
}

