import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'
import { Account } from '../auth/Account'
import { BRAND } from '../brand'
import { PLAYERS_PATH } from '../routes'

// Home sections by their id, and the players page, in nav order.
const LINKS = [
  { key: 'standings', to: '/#standings' },
  { key: 'schedule', to: '/#schedule' },
  { key: 'calendar', to: '/#calendar' },
  { key: 'playoffs', to: '/#playoffs' },
  { key: 'players', to: PLAYERS_PATH },
  { key: 'rules', to: '/#rules' },
] as const

export function Nav() {
  const { t, i18n } = useTranslation()
  const { pathname } = useLocation()
  const [open, setOpen] = useState(false)
  const other = i18n.language === 'en' ? 'pt-BR' : 'en'

  return (
    <nav className="nav" aria-label={t('nav.label')} data-open={open || undefined}>
      <div className="container nav__inner">
        <Link className="nav__brand" to="/#top">
          {BRAND[0]} <span>{BRAND[1]}</span>
        </Link>
        <ul className="nav__links" id="nav-links">
          {LINKS.map(({ key, to }) => (
            <li key={key}>
              <Link
                className="nav__link"
                to={to}
                aria-current={to === PLAYERS_PATH && pathname.startsWith(PLAYERS_PATH) ? 'page' : undefined}
                onClick={() => setOpen(false)}
              >
                {t(`nav.${key}`)}
              </Link>
            </li>
          ))}
        </ul>
        <button
          className="btn btn--ghost btn--sm"
          type="button"
          lang={other}
          aria-label={t('nav.switchLanguage')}
          onClick={() => i18n.changeLanguage(other)}
        >
          {t('nav.otherLanguage')}
        </button>
        <Account />
        <button
          className="btn btn--ghost btn--sm nav__toggle"
          type="button"
          aria-expanded={open}
          aria-controls="nav-links"
          onClick={() => setOpen(!open)}
        >
          {t('nav.menu')}
        </button>
      </div>
    </nav>
  )
}
