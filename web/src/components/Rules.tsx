import { useTranslation } from 'react-i18next'
import type { Season } from '../api'
import { ART, hideOnError } from '../art'

type StageRule = 'format' | 'semifinal' | 'final'

// Rules about playing the week and the series, after the stage cards
// (docs/league_rules.md: Weekly cycle, Playing a series, Format).
const PLAY_RULES = ['scheduling', 'weekend', 'walkover', 'draft', 'roster', 'tiebreak'] as const

export function Rules({ season }: { season: Season }) {
  const { t } = useTranslation()

  const rounds = season.stages.filter((s) => s.kind === 'round')
  const semifinal = season.stages.find((s) => s.kind === 'semifinal')
  const final = season.stages.find((s) => s.kind === 'final')

  const stageRules: [StageRule, string, Record<string, number | undefined>][] = [
    ['format', ART.regularSeason, { bestOf: rounds[0]?.bestOf, series: season.progress.total, rounds: rounds.length }],
    ['semifinal', ART.semifinal, { bestOf: semifinal?.bestOf }],
    ['final', ART.final, { bestOf: final?.bestOf }],
  ]

  return (
    <>
      <div className="grid-cards">
        {stageRules.map(([key, art, values]) => (
          <article key={key} className="card card--image">
            <div className="card__media">
              <img src={art} alt="" onError={hideOnError} />
            </div>
            <div className="card__body">
              <h3 className="card__title">{t(`rules.${key}.title`)}</h3>
              <p>{t(`rules.${key}.body`, values)}</p>
            </div>
          </article>
        ))}
      </div>
      <div className="grid-cards rules__more">
        {PLAY_RULES.map((key) => (
          <article key={key} className="card card--rule">
            <h3 className="card__title">{t(`rules.${key}.title`)}</h3>
            <p>{t(`rules.${key}.body`)}</p>
          </article>
        ))}
      </div>
    </>
  )
}
