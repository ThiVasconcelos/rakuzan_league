import type { ReactNode } from 'react'
import type { Lane } from './api'

// Our own role drawings (design-manual → Role views, Role icon) on the Icon
// grid: top, mid and bot as their lane over a faint minimap frame, jungle a
// pine, support a shield. Decorative: the role's name beside it carries the
// meaning.
const FRAME = <rect className="role-icon__frame" x="3" y="3" width="18" height="18" rx="2" />

const ROLE_ICONS: Record<Lane, ReactNode> = {
  top: (
    <>
      {FRAME}
      <path d="M7 17V7h10" />
    </>
  ),
  jungle: <path d="M12 3 7 10h3l-4 6h12l-4-6h3ZM12 16v5" />,
  mid: (
    <>
      {FRAME}
      <path d="M7 17 17 7" />
    </>
  ),
  bot: (
    <>
      {FRAME}
      <path d="M7 17h10V7" />
    </>
  ),
  support: <path d="M12 3 5 6v5c0 4.5 3 8 7 10 4-2 7-5.5 7-10V6Z" />,
}

export function RoleIcon({ role }: { role: Lane }) {
  return (
    <svg className="icon role-icon" viewBox="0 0 24 24" aria-hidden="true">
      {ROLE_ICONS[role]}
    </svg>
  )
}
