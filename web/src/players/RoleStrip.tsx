import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { formatNumber } from '../format'
import { gamesAll, gamesAt, LANES, type RoleGames, type View } from './api'
import { ALL_ROLE, type Role } from './card'
import { RoleIcon } from './RoleIcon'
import { useTip } from './useTip'

interface Props {
  view: View
  roles: RoleGames[] // the view's games per role
  min: number // the fewest games that offer a role in this view
  selected: Role | null
  onSelect: (role: Role) => void
}

// "48 jogos · 27V-21D · 56%": a role's games, record and win rate.
function useRoleNumbers() {
  const { t, i18n } = useTranslation('players')
  return (view: View, r: RoleGames) =>
    r.games === 0
      ? t(`strip.none.${view}`)
      : t(`strip.numbers.${view}`, {
          count: r.games,
          wins: r.wins,
          losses: r.games - r.wins,
          rate: formatNumber(r.wins / r.games, i18n.language, { style: 'percent', maximumFractionDigits: 0 }),
        })
}

// The player page's role strip (design-manual → Role views): five fixed
// roles, each with its share of the view's games; a role under the minimum
// is dimmed and its tap explains why instead of selecting it.
export function RoleStrip({ view, roles, min, selected, onSelect }: Props) {
  const { t } = useTranslation(['players', 'translation'])
  const numbers = useRoleNumbers()
  const all = gamesAll(roles)
  const total = all.games
  const chosen = selected === ALL_ROLE ? all : selected ? gamesAt(roles, selected) : undefined
  // The five lanes, then every lane together ("Geral": the user,
  // 2026-12-06), a full bar when the view has any game.
  const rows: [Role, RoleGames][] = [...LANES.map((role): [Role, RoleGames] => [role, gamesAt(roles, role)]), [ALL_ROLE, all]]
  return (
    <>
      <div className="role-strip" role="group" aria-label={t('strip.label')}>
        {rows.map(([role, r]) => (
          <StripRow
            key={role}
            role={role}
            name={t(`position.${role}`, { ns: 'translation' })}
            numbers={numbers(view, r)}
            games={r.games}
            share={total > 0 ? r.games / total : 0}
            offered={r.games >= min}
            pressed={selected === role}
            why={r.games === 0 ? t(`strip.none.${view}`) : t('strip.under', { count: r.games, min })}
            onSelect={onSelect}
          />
        ))}
      </div>
      {chosen && selected && (
        <p className="role-strip__selected" aria-hidden="true">
          {t(`position.${selected}`, { ns: 'translation' })} · {numbers(view, chosen)}
        </p>
      )}
    </>
  )
}

interface RowProps {
  role: Role
  name: string
  numbers: string
  games: number
  share: number // 0–1 of the view's games
  offered: boolean
  pressed: boolean
  why: string // a dimmed row's tip
  onSelect: (role: Role) => void
}

function StripRow({ role, name, numbers, games, share, offered, pressed, why, onSelect }: RowProps) {
  const { t } = useTranslation('players')
  const { props, open, tip } = useTip(
    <>
      <strong>{name}</strong> {why}
    </>,
  )
  const body = (
    <>
      <RoleIcon role={role} />
      <span className="role-strip__name">{name}</span>
      <span className="role-strip__bar" aria-hidden="true">
        <span style={{ '--share': `${(share * 100).toFixed(1)}%` } as CSSProperties} />
      </span>
      <span className="role-strip__games">{games}</span>
      <span className="role-strip__numbers">{numbers}</span>
    </>
  )
  const label = t('strip.row', { role: name, numbers })
  if (offered) {
    return (
      <button type="button" className="role-strip__row" aria-pressed={pressed} aria-label={label} onClick={() => onSelect(role)}>
        {body}
      </button>
    )
  }
  return (
    <>
      <button {...props} className="role-strip__row" aria-disabled="true" aria-pressed={pressed} aria-label={label} data-open={open || undefined}>
        {body}
      </button>
      {tip}
    </>
  )
}
