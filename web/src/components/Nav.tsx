import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Account } from '../auth/Account'
import { BRAND } from '../brand'

const SECTIONS = ['standings', 'schedule', 'playoffs', 'teams', 'rules'] as const

export function Nav() {
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState(false)
  const other = i18n.language === 'en' ? 'pt-BR' : 'en'

  return (
    <nav className="nav" aria-label={t('nav.label')} data-open={open || undefined}>
      <div className="container nav__inner">
        <a className="nav__brand" href="#top">
          {BRAND[0]} <span>{BRAND[1]}</span>
        </a>
        <ul className="nav__links" id="nav-links">
          {SECTIONS.map((id) => (
            <li key={id}>
              <a className="nav__link" href={`#${id}`} onClick={() => setOpen(false)}>
                {t(`nav.${id}`)}
              </a>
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
