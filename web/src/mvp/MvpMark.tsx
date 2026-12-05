// Our crown (design-manual → MVP poll): outlined while a poll is open or
// ended without votes, filled for a winner. Decorative — the words beside
// it say "MVP". The manual's demos repeat the drawing.
export function MvpMark({ won }: { won?: boolean }) {
  return (
    <svg className={won ? 'mvp-mark mvp-mark--won' : 'mvp-mark'} viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path className="mvp-mark__crown" d="M5 18 3 8l5.5 4L12 5l3.5 7L21 8l-2 10Z" />
      <path d="M5 21h14" />
    </svg>
  )
}
