import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { DiscordMark } from '../auth/DiscordMark'
import { Link } from 'react-router'
import { Icon } from '../components/Icon'
import { JOIN_PATH } from '../routes'

// How to get into the league, in four steps that light up one after
// another (design-manual → Join tour; the user, 2026-12-06: "um tutorial
// simples, uma animação em CSS e HTML"). The scenes are drawings; the
// words under them carry the meaning.
export function JoinTour({ titled = true, cta = false }: { titled?: boolean; cta?: boolean }) {
  const { t } = useTranslation('join')
  const id = useId()
  return (
    <section className="join-tour" aria-labelledby={titled ? `${id}title` : undefined} aria-label={titled ? undefined : t('tour.title')}>
      {titled && (
        <h2 className="join-tour__title" id={`${id}title`}>
          {t('tour.title')}
        </h2>
      )}
      <ol className="join-tour__steps">
        <li className="join-tour__step" style={{ '--i': 0 } as React.CSSProperties}>
          <div className="join-tour__scene" aria-hidden="true">
            <span className="join-tour__discord">
              <DiscordMark />
            </span>
            <span className="join-tour__pill">{t('tour.discord.pill')}</span>
          </div>
          <h3 className="join-tour__step-title">{t('tour.discord.title')}</h3>
          <p className="join-tour__step-body">{t('tour.discord.body')}</p>
        </li>
        <li className="join-tour__step" style={{ '--i': 1 } as React.CSSProperties}>
          <div className="join-tour__scene join-tour__scene--paths" aria-hidden="true">
            <span className="join-tour__tile">
              <span className="join-tour__mark">
                <Icon name="check" />
              </span>
              {t('paths.claim.title')}
            </span>
            <span className="join-tour__tile">
              <span className="join-tour__mark">+</span>
              {t('paths.freeAgent.title')}
            </span>
            <span className="join-tour__tile">
              <span className="join-tour__mark">+</span>
              {t('paths.team.title')}
            </span>
          </div>
          <h3 className="join-tour__step-title">{t('tour.path.title')}</h3>
          <p className="join-tour__step-body">{t('tour.path.body')}</p>
        </li>
        <li className="join-tour__step" style={{ '--i': 2 } as React.CSSProperties}>
          <div className="join-tour__scene join-tour__scene--proof" aria-hidden="true">
            <span className="join-tour__icon-frame">
              <span className="join-tour__icon-face" />
            </span>
            <span className="join-tour__or">{t('tour.proof.or')}</span>
            <span className="join-tour__stamp">
              <Icon name="check" />
            </span>
          </div>
          <h3 className="join-tour__step-title">{t('tour.proof.title')}</h3>
          <p className="join-tour__step-body">{t('tour.proof.body')}</p>
        </li>
        <li className="join-tour__step" style={{ '--i': 3 } as React.CSSProperties}>
          <div className="join-tour__scene" aria-hidden="true">
            <span className="join-tour__card">
              <span className="join-tour__card-art" />
              <span className="join-tour__card-name" />
              <svg className="join-tour__card-radar" viewBox="0 0 60 60">
                <polygon points="30,4 54,20 46,52 14,52 6,20" />
                <polygon className="join-tour__card-series" points="30,12 46,24 40,44 20,44 14,24" />
              </svg>
            </span>
          </div>
          <h3 className="join-tour__step-title">{t('tour.card.title')}</h3>
          <p className="join-tour__step-body">{t('tour.card.body')}</p>
        </li>
      </ol>
      {cta && (
        <p className="join-tour__cta">
          <Link className="btn btn--primary" to={JOIN_PATH}>
            {t('tour.cta')}
          </Link>
        </p>
      )}
    </section>
  )
}
