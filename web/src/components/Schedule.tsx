import { Fragment } from 'react'
import { useTranslation } from 'react-i18next'
import type { Break, Season, Team } from '../api'
import { formatDay } from '../format'
import { StageBlock } from './StageBlock'

export function Schedule({ season, teams }: { season: Season; teams: Map<number, Team> }) {
  const { t, i18n } = useTranslation()
  const day = (date: string) => formatDay(date, i18n.language)
  const rounds = season.stages.filter((s) => s.kind === 'round')

  // Each break is announced right before the first round after it.
  const breakBefore = new Map<number, Break>()
  for (const b of season.breaks) {
    const next = rounds.find((r) => r.startsOn > b.endsOn)
    if (next) breakBefore.set(next.id, b)
  }

  return rounds.map((stage) => {
    const pause = breakBefore.get(stage.id)
    return (
      <Fragment key={stage.id}>
        {pause && (
          <p className="notice">
            {t('schedule.break', { from: day(pause.startsOn), to: day(pause.endsOn), resume: day(stage.startsOn) })}
          </p>
        )}
        <StageBlock stage={stage} timeZone={season.timezone} teams={teams} />
      </Fragment>
    )
  })
}
