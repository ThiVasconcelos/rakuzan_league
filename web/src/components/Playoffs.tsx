import { useTranslation } from 'react-i18next'
import type { Season, Team } from '../api'
import { formatDay } from '../format'
import { StageBlock } from './StageBlock'

export function Playoffs({ season, teams }: { season: Season; teams: Map<number, Team> }) {
  const { t, i18n } = useTranslation()

  return (
    <>
      {season.stages
        .filter((s) => s.kind !== 'round')
        .map((stage) => (
          <StageBlock key={stage.id} stage={stage} timeZone={season.timezone} teams={teams} />
        ))}
      {season.reserveDay && (
        <p className="notice">{t('playoffs.reserve', { day: formatDay(season.reserveDay, i18n.language) })}</p>
      )}
    </>
  )
}
