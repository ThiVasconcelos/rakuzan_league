import { useTranslation } from 'react-i18next'
import type { Season } from '../api'
import { ART, hideOnError } from '../art'
import { BRAND } from '../brand'

export function Hero({ season }: { season: Season }) {
  const { t } = useTranslation()
  const regular = season.stages.find((s) => s.kind === 'round')
  const playoff = season.stages.find((s) => s.kind !== 'round')
  const { closed, total } = season.progress

  return (
    <header className="hero" id="top">
      <img className="hero__art" src={ART.hero} alt="" onError={hideOnError} />
      <div className="container hero__content">
        <h1 className="hero__title">
          {BRAND[0]}
          <span>{BRAND[1]}</span>
        </h1>
        <p className="hero__lead">
          {t('hero.lead', { teams: season.teams.length, bestOf: regular?.bestOf, playoffBestOf: playoff?.bestOf })}
        </p>
        <div className="hero__actions">
          <a className="btn btn--primary" href="#schedule">
            {t('hero.ctaSchedule')}
          </a>
          <a className="btn btn--ghost" href="#standings">
            {t('hero.ctaStandings')}
          </a>
        </div>
        <div className="hero__progress">
          <progress className="progress" max={total} value={closed} aria-labelledby="progress-label" />
          <p className="progress__label" id="progress-label">
            {t('hero.progress', { closed, total })}
          </p>
        </div>
      </div>
    </header>
  )
}
