// The mini card growing into the big card and back (docs/players.md): a
// View Transition where both carry view-transition-name player-{id}.
// Without support, or with reduced motion, the page just changes.

let arrive: (() => void) | undefined

// The longest the old page stays frozen while the new one renders.
const MAX_WAIT_MS = 500

export const morphName = (id: number) => `player-${id}`

export function morph(update: () => void) {
  if (!document.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    update()
    return
  }
  document.startViewTransition(
    () =>
      new Promise<void>((resolve) => {
        arrive = resolve
        update()
        setTimeout(resolve, MAX_WAIT_MS)
      }),
  )
}

// The destination page calls this from a layout effect once the element that
// morphs is in the DOM (and the scroll is where it belongs).
export function arrived() {
  arrive?.()
  arrive = undefined
}

// Where each visit of the list (a history entry) was scrolled when the
// visitor opened a player, so Back returns there.
export const listScroll = new Map<string, number>()
