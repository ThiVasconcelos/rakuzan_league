import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Season } from '../api'
import { ART, hideOnError } from '../art'
import { BRAND } from '../brand'
import { formatNumber } from '../format'
import { JOIN_PATH } from '../routes'

// Without a season (still loading) the lead and progress are skeletons;
// art, title and actions never depend on data, so they show at once.
export function Hero({ season }: { season?: Season }) {
  const { t, i18n } = useTranslation()
  const regular = season?.stages.find((s) => s.kind === 'round')
  const playoff = season?.stages.find((s) => s.kind !== 'round')

  return (
    <header className="hero" id="top">
      <img className="hero__art" src={ART.hero} alt="" onError={hideOnError} />
      <div className="container hero__content">
        <h1 className="hero__title">
          {BRAND[0]}
          <span>{BRAND[1]}</span>
        </h1>
        {season ? (
          <p className="hero__lead">
            {t('hero.lead', { teams: season.teams.length, bestOf: regular?.bestOf, playoffBestOf: playoff?.bestOf })}
          </p>
        ) : (
          <div className="hero__lead" aria-hidden="true">
            <span className="skeleton" />
            <span className="skeleton skeleton--short" />
          </div>
        )}
        <div className="hero__actions">
          <a className="btn btn--primary" href="#schedule">
            {t('hero.ctaSchedule')}
          </a>
          <a className="btn btn--ghost" href="#standings">
            {t('hero.ctaStandings')}
          </a>
          <Link className="btn btn--ghost" to={JOIN_PATH}>
            {t('hero.ctaJoin')}
          </Link>
        </div>
        {season ? (
          <div className="hero__progress">
            <progress
              className="progress"
              max={season.progress.total}
              value={season.progress.closed}
              aria-labelledby="progress-label"
            />
            <p className="progress__label" id="progress-label">
              {t('hero.progress', {
                closed: formatNumber(season.progress.closed, i18n.language),
                total: formatNumber(season.progress.total, i18n.language),
              })}
            </p>
          </div>
        ) : (
          <div className="hero__progress" aria-hidden="true">
            <span className="skeleton skeleton--bar" />
            <span className="skeleton skeleton--name progress__label" />
          </div>
        )}
      </div>
    </header>
  )
}
