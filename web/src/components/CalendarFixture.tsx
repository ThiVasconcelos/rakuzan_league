import { useTranslation } from 'react-i18next'
import type { Series, Slot, Team } from '../api'
import { formatDateTime } from '../format'
import { Basketball } from './Basketball'
import { TeamTag } from './TeamTag'

interface Props {
  series: Series
  teams: Map<number, Team>
  timeZone: string
  // The day is already on screen (calendar tooltip): show the time only.
  timeOnly?: boolean
}

// One series in a line (design-manual → Fixture): tags, then time or result.
// Too narrow for one line, the time or result wraps below the teams.
export function Fixture({ series, teams, timeZone, timeOnly }: Props) {
  const { t, i18n } = useTranslation()
  const teamA = series.teamA === null ? undefined : teams.get(series.teamA)
  const teamB = series.teamB === null ? undefined : teams.get(series.teamB)
  const name = (team: Team | undefined, slot: Slot | undefined) => team?.name ?? (slot ? t(`slot.${slot}`) : '')

  return (
    <span className="fixture">
      <span className="fixture__teams">
        <Side team={teamA} slot={series.slotA} />
        <span className="fixture__vs" aria-hidden="true">
          ×
        </span>
        <Side team={teamB} slot={series.slotB} />
        <span className="sr-only">{t('calendar.versus', { a: name(teamA, series.slotA), b: name(teamB, series.slotB) })}</span>
      </span>
      <span className="fixture__meta">
        <Meta series={series} timeZone={timeZone} timeOnly={timeOnly} lng={i18n.language} />
      </span>
    </span>
  )
}

function Side({ team, slot }: { team?: Team; slot?: Slot }) {
  const { t } = useTranslation()
  if (team) return <TeamTag team={team} />
  return (
    <span className="fixture__slot" aria-hidden="true">
      {slot && t(`slot.${slot}`)}
    </span>
  )
}

function Meta({ series, timeZone, timeOnly, lng }: Omit<Props, 'teams'> & { lng: string }) {
  const { t } = useTranslation()
  if (series.scoreA !== null && series.scoreB !== null) {
    const score = `${series.scoreA}–${series.scoreB}`
    return series.status === 'walkover' ? `${score} ${t('status.walkover')}` : score
  }
  if (series.status === 'awaiting_result' || series.status === 'walkover_overdue') return t(`status.${series.status}`)
  if (!series.scheduledAt) return t('calendar.noTime')
  return (
    <>
      <span className="ball-ring">
        <Basketball size="sm" />
      </span>
      {timeOnly ? formatTime(series.scheduledAt, lng, timeZone) : formatDateTime(series.scheduledAt, lng, timeZone)}
    </>
  )
}

function formatTime(iso: string, lng: string, timeZone: string): string {
  return new Intl.DateTimeFormat(lng, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone }).format(
    new Date(iso),
  )
}
