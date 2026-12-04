import { useTranslation } from 'react-i18next'
import type { Stage, Team } from '../api'
import { formatDay } from '../format'
import { stageTitle } from '../season'
import { SeriesCard } from './SeriesCard'

interface Props {
  stage: Stage
  timeZone: string
  teams: Map<number, Team>
}

export function StageBlock({ stage, timeZone, teams }: Props) {
  const { t, i18n } = useTranslation()
  const day = (date: string) => formatDay(date, i18n.language)

  return (
    <div className="stage">
      <h3 className="t-title">{stageTitle(t, stage)}</h3>
      <p className="stage__info">
        {t('stage.window', {
          from: day(stage.startsOn),
          to: day(stage.schedulingEnds),
          saturday: day(stage.weekendStarts),
          sunday: day(stage.weekendEnds),
        })}
      </p>
      {stage.series.map((series) => (
        <SeriesCard key={series.id} series={series} bestOf={stage.bestOf} timeZone={timeZone} teams={teams} />
      ))}
    </div>
  )
}
