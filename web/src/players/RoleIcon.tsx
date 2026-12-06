import type { ReactNode } from 'react'
import type { Role } from './card'

// Our own role drawings (design-manual → Role views, Role icon) on the Icon
// grid: top, mid and bot as their lane over a faint minimap frame, jungle a
// pine, support a shield. Decorative: the role's name beside it carries the
// meaning.
const FRAME = <rect className="role-icon__frame" x="3" y="3" width="18" height="18" rx="2" />

const ROLE_ICONS: Record<Role, ReactNode> = {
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
  // Every lane together: the minimap frame with all three lanes.
  all: (
    <>
      {FRAME}
      <path d="M7 17V7h10M7 17 17 7M7 17h10V7" />
    </>
  ),
}

export function RoleIcon({ role }: { role: Role }) {
  return (
    <svg className="icon role-icon" viewBox="0 0 24 24" aria-hidden="true">
      {ROLE_ICONS[role]}
    </svg>
  )
}
