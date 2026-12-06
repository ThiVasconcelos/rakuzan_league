import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { formatNumber } from '../format'
import { gamesAt, type Lane, LANES, type RoleGames, type View } from './api'
import { RoleIcon } from './RoleIcon'
import { useTip } from './useTip'

interface Props {
  view: View
  roles: RoleGames[] // the view's games per role
  min: number // the fewest games that offer a role in this view
  selected: Lane | null
  onSelect: (role: Lane) => void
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
  const total = roles.reduce((sum, r) => sum + r.games, 0)
  const chosen = selected ? gamesAt(roles, selected) : undefined
  return (
    <>
      <div className="role-strip" role="group" aria-label={t('strip.label')}>
        {LANES.map((role) => {
          const r = gamesAt(roles, role)
          return (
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
          )
        })}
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
  role: Lane
  name: string
  numbers: string
  games: number
  share: number // 0–1 of the view's games
  offered: boolean
  pressed: boolean
  why: string // a dimmed row's tip
  onSelect: (role: Lane) => void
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
