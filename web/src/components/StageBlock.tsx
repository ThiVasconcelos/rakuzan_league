import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Stage, Team } from '../api'
import { formatDay } from '../format'
import { StageMvp } from '../mvp/PollStrip'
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
  const ref = useRef<HTMLDivElement>(null)
  const [shown, setShown] = useState(false)

  // Its series cards enter one after another the first time the stage is
  // seen (design-manual → Motion); CSS skips it under reduced motion.
  useEffect(() => {
    const el = ref.current
    if (!el || shown) return
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (!entry.isIntersecting) return
        setShown(true)
        observer.disconnect()
      },
      { threshold: 0.15 },
    )
    observer.observe(el)
    return () => observer.disconnect()
  }, [shown])

  return (
    <div className="stage" ref={ref} data-reveal={shown ? 'shown' : 'waiting'}>
      <h3 className="t-title">{stageTitle(t, stage)}</h3>
      <p className="stage__info">
        {t('stage.window', {
          from: day(stage.startsOn),
          to: day(stage.schedulingEnds),
          saturday: day(stage.weekendStarts),
          sunday: day(stage.weekendEnds),
        })}
      </p>
      {stage.series.map((series, i) => (
        <SeriesCard key={series.id} series={series} bestOf={stage.bestOf} timeZone={timeZone} teams={teams} order={i} />
      ))}
      <StageMvp stage={stage} teams={teams} timeZone={timeZone} />
    </div>
  )
}
