import { useTranslation } from 'react-i18next'
import type { Series, SeriesStatus, Slot, Team } from '../api'
import { formatDateTime } from '../format'
import { TeamTag } from './TeamTag'

// Chip mapping: design-manual/README.md → Chip.
const STATUS_CHIP: Record<SeriesStatus, string> = {
  awaiting_schedule: 'chip',
  scheduled: 'chip chip--gold',
  awaiting_result: 'chip chip--accent',
  walkover_overdue: 'chip chip--warning',
  finished: 'chip chip--success',
  walkover: 'chip chip--warning',
}

interface Props {
  series: Series
  bestOf: number
  timeZone: string
  teams: Map<number, Team>
}

export function SeriesCard({ series, bestOf, timeZone, teams }: Props) {
  const { t, i18n } = useTranslation()
  const teamA = series.teamA === null ? undefined : teams.get(series.teamA)
  const teamB = series.teamB === null ? undefined : teams.get(series.teamB)
  const winner = series.winnerId === null ? undefined : teams.get(series.winnerId)
  const loser = winner === undefined ? null : winner === teamA ? 'b' : 'a'

  const status =
    series.status === 'scheduled' && series.scheduledAt
      ? t('status.scheduled', { when: formatDateTime(series.scheduledAt, i18n.language, timeZone) })
      : t(`status.${series.status}`)

  return (
    <article className="series">
      <Side team={teamA} slot={series.slotA} loser={loser === 'a'} />
      {series.scoreA !== null && series.scoreB !== null ? (
        <div className="series__center">
          {winner && (
            <span className="sr-only">
              {t(series.status === 'walkover' ? 'series.wonByWalkover' : 'series.won', { team: winner.name })}
            </span>
          )}
          <span className={loser === 'a' ? 'is-loser' : undefined}>{series.scoreA}</span>
          {' – '}
          <span className={loser === 'b' ? 'is-loser' : undefined}>{series.scoreB}</span>
        </div>
      ) : (
        <div className="series__center series__center--pending">{t('series.bestOf', { count: bestOf })}</div>
      )}
      <Side team={teamB} slot={series.slotB} loser={loser === 'b'} sideB />
      <div className="series__meta">
        <span className={STATUS_CHIP[series.status]}>{status}</span>
      </div>
    </article>
  )
}

function Side({ team, slot, loser, sideB }: { team?: Team; slot?: Slot; loser: boolean; sideB?: boolean }) {
  const { t } = useTranslation()
  const className = ['series__team', sideB && 'series__team--b', loser && 'series__team--loser']
    .filter(Boolean)
    .join(' ')
  return (
    <div className={className}>
      {team ? (
        <>
          <TeamTag team={team} />
          {team.name}
        </>
      ) : (
        slot && <span className="series__slot">{t(`slot.${slot}`)}</span>
      )}
    </div>
  )
}
