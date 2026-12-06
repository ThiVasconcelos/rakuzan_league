import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Series, SeriesStatus, Slot, Team } from '../api'
import { formatDateTime, formatNumber } from '../format'
import { SeriesMvp } from '../mvp/PollStrip'
import { GAMES_PATH } from '../routes'
import { isDoubleWalkover, teamStyle } from '../season'
import { Icon, type IconName } from './Icon'
import { TeamLink } from './TeamTag'

// Chip and icon by status: design-manual/README.md → Chip.
const STATUS_CHIP: Record<SeriesStatus, [string, IconName]> = {
  awaiting_schedule: ['chip', 'calendar'],
  scheduled: ['chip chip--gold', 'clock'],
  awaiting_result: ['chip chip--accent', 'hourglass'],
  walkover_overdue: ['chip chip--warning', 'alert'],
  finished: ['chip chip--success', 'check'],
  walkover: ['chip chip--warning', 'alert'],
}

type Result = 'winner' | 'loser'

interface Props {
  series: Series
  bestOf: number
  timeZone: string
  teams: Map<number, Team>
  order: number // position in its stage: cards enter one after another
}

export function SeriesCard({ series, bestOf, timeZone, teams, order }: Props) {
  const { t, i18n } = useTranslation()
  const teamA = series.teamA === null ? undefined : teams.get(series.teamA)
  const teamB = series.teamB === null ? undefined : teams.get(series.teamB)
  const winner = series.winnerId === null ? undefined : teams.get(series.winnerId)
  const won = winner === undefined ? null : winner === teamA ? 'a' : 'b'
  const bothLost = isDoubleWalkover(series)
  const result = (side: 'a' | 'b'): Result | undefined =>
    bothLost ? 'loser' : won === null ? undefined : won === side ? 'winner' : 'loser'

  // The winner's color edges the card on its side (design-manual → Series card).
  const style = { ...(winner && teamStyle(winner)), '--i': order } as CSSProperties

  return (
    <article className={won ? `series series--won-${won}` : 'series'} style={style}>
      <Side team={teamA} slot={series.slotA} result={result('a')} />
      {series.scoreA !== null && series.scoreB !== null ? (
        <div className="series__center">
          {winner && (
            <span className="sr-only">
              {t(series.status === 'walkover' ? 'series.wonByWalkover' : 'series.won', { team: winner.name })}
            </span>
          )}
          <span className={result('a') === 'loser' ? 'is-loser' : undefined}>{formatNumber(series.scoreA, i18n.language)}</span>
          {' – '}
          <span className={result('b') === 'loser' ? 'is-loser' : undefined}>{formatNumber(series.scoreB, i18n.language)}</span>
        </div>
      ) : (
        <div className="series__center series__center--pending">{t('series.bestOf', { count: bestOf })}</div>
      )}
      <Side team={teamB} slot={series.slotB} result={result('b')} sideB />
      <div className="series__meta">
        <SeriesStatusChip series={series} timeZone={timeZone} />
        {series.games > 0 && (
          <Link className="text-link series__games" to={`${GAMES_PATH}/${series.id}`}>
            {t('series.games', { count: series.games })}
          </Link>
        )}
      </div>
      <SeriesMvp series={series} teams={teams} timeZone={timeZone} />
    </article>
  )
}

// A series' status as a chip, icon + label; a scheduled one names its time,
// a double walkover says both teams lost.
export function SeriesStatusChip({ series, timeZone }: { series: Series; timeZone: string }) {
  const { t, i18n } = useTranslation()
  const [chip, icon] = STATUS_CHIP[series.status]
  return (
    <span className={chip}>
      <Icon name={icon} />
      {series.status === 'scheduled' && series.scheduledAt
        ? t('status.scheduled', { when: formatDateTime(series.scheduledAt, i18n.language, timeZone) })
        : isDoubleWalkover(series)
          ? t('series.doubleWalkover')
          : t(`status.${series.status}`)}
    </span>
  )
}

function Side({ team, slot, result, sideB }: { team?: Team; slot?: Slot; result?: Result; sideB?: boolean }) {
  const { t } = useTranslation()
  const className = ['series__team', sideB && 'series__team--b', result && `series__team--${result}`]
    .filter(Boolean)
    .join(' ')
  if (team) return <TeamLink team={team} className={className} />
  return <div className={className}>{slot && <span className="series__slot">{t(`slot.${slot}`)}</span>}</div>
}
