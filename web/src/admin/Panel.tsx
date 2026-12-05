import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { type Me, rememberSignInPage, SIGN_IN_URL, useMe } from '../auth/useMe'
import { Footer } from '../components/Footer'
import { Icon } from '../components/Icon'
import { Nav } from '../components/Nav'
import { ErrorState } from '../players/ErrorState'
import type { Action } from './action'
import type { ErrorCode } from './api'
import './admin.css'

// The page around a panel: the site's nav and footer, and the sign-in gate
// (design-manual → Panels). children gets the signed-in user.
export function PanelPage({ children }: { children: (me: Me) => ReactNode }) {
  const { t } = useTranslation('admin')
  const [state] = useMe()
  return (
    <>
      <Nav />
      <main className="container panel">
        {state.status === 'signedIn' ? (
          children(state.me)
        ) : state.status === 'loading' ? (
          <p className="status-screen" role="status">
            {t('gate.loading')}
          </p>
        ) : state.status === 'signedOut' ? (
          <div className="status-screen">
            <p>{t('gate.signIn')}</p>
            <a className="btn btn--primary" href={SIGN_IN_URL} onClick={rememberSignInPage}>
              {t('gate.signInButton')}
            </a>
          </div>
        ) : (
          <Refused message={t('gate.unavailable')} />
        )}
      </main>
      <Footer />
    </>
  )
}

// One line on why the page shows nothing, and the way home.
export function Refused({ message }: { message: string }) {
  const { t } = useTranslation('admin')
  return (
    <div className="status-screen">
      <p>{message}</p>
      <Link className="btn btn--ghost" to="/">
        {t('gate.home')}
      </Link>
    </div>
  )
}

// A load that failed, with a retry.
export function LoadError({ code, retry }: { code: ErrorCode; retry: () => void }) {
  const { t } = useTranslation('admin')
  return <ErrorState message={t(`errors.${code}`)} retry={retry} />
}

export function PanelHead({ role, title, children }: { role: string; title: string; children?: ReactNode }) {
  return (
    <header className="panel-head">
      <span className="panel-head__role">{role}</span>
      <h1 className="panel-head__title">{title}</h1>
      {children}
    </header>
  )
}

// The last write's outcome where it was made: a polite line when it went
// through, an alert when it did not.
export function ActionStatus({ action }: { action: Action }) {
  const { t } = useTranslation('admin')
  if (action.error)
    return (
      <span className="panel-status panel-status--error" role="alert">
        <Icon name="alert" />
        {t(`errors.${action.error}`)}
      </span>
    )
  return (
    <span className="panel-status" role="status">
      {action.done && (
        <>
          <Icon name="check" />
          {action.done}
        </>
      )}
    </span>
  )
}
