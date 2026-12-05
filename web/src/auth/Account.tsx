import { type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router'
import { ADMIN_PATH, JOIN_PATH, PLAYERS_PATH, PRESIDENT_PATH } from '../routes'
import './auth.css'
import { DiscordMark } from './DiscordMark'
import { type Me, rememberSignInPage, SIGN_IN_URL, takeSignInPage, useMe } from './useMe'

// Sign-in failures the server sends back as ?authError= (internal/api/auth.go).
const SIGN_IN_ERRORS = ['access_denied', 'invalid_state', 'discord_failed', 'internal'] as const
type SignInError = (typeof SIGN_IN_ERRORS)[number]

function signInError(value: string | null): SignInError | null {
  if (value === null) return null
  return SIGN_IN_ERRORS.find((code) => code === value) ?? 'internal'
}

// The nav's account control: a sign-in link, or the user's avatar opening
// their account dialog. Nothing while loading or when sign-in is off.
export function Account() {
  const [state, signOut] = useMe()
  const signedIn = state.status === 'signedIn'
  const { pathname } = useLocation()
  const navigate = useNavigate()

  // Discord lands every sign-in on the home page: go on to the page the user
  // signed in from.
  useEffect(() => {
    if (!signedIn || pathname !== '/') return
    const page = takeSignInPage()
    if (page && page !== '/') navigate(page, { replace: true })
  }, [signedIn, pathname, navigate])

  return (
    <>
      {state.status === 'signedOut' && <SignInLink />}
      {state.status === 'signedIn' && <AccountMenu me={state.me} signOut={signOut} />}
      <SignInFailed />
    </>
  )
}

function SignInLink() {
  const { t } = useTranslation('auth')
  return (
    <a className="signin" href={SIGN_IN_URL} onClick={rememberSignInPage}>
      <span className="signin__item">
        <DiscordMark />
        <span className="sr-only-below-md">{t('signIn')}</span>
      </span>
    </a>
  )
}

// The player the account is linked to, or the way to get one.
function AccountPlayer({ player, close }: { player: Me['player']; close: () => void }) {
  const { t } = useTranslation('auth')
  const titleId = useId()
  return (
    <section className="account-player" aria-labelledby={titleId}>
      <h3 className="account-player__title" id={titleId}>
        {t('player.title')}
      </h3>
      {player ? (
        <>
          <p className="account-player__name">
            {player.nickname}
            {player.riotId && <span className="account-player__riot">{player.riotId}</span>}
          </p>
          {/* The player page puts the slug in the address itself. */}
          <Link className="btn btn--ghost btn--sm" to={`${PLAYERS_PATH}/${player.id}`} onClick={close}>
            {t('player.page')}
          </Link>
        </>
      ) : (
        <>
          <p className="account-text">{t('player.none')}</p>
          <Link className="btn btn--ghost btn--sm" to={JOIN_PATH} onClick={close}>
            {t('player.join')}
          </Link>
        </>
      )}
    </section>
  )
}

// The panels the user may open: the admin's, the president's.
function AccountPanels({ me, close }: { me: Me; close: () => void }) {
  const { t } = useTranslation('auth')
  const titleId = useId()
  const admin = me.roles.includes('admin')
  const president = typeof me.presides === 'number'
  if (!admin && !president) return null
  return (
    <section className="account-player" aria-labelledby={titleId}>
      <h3 className="account-player__title" id={titleId}>
        {t('panels.title')}
      </h3>
      <p className="panel-actions">
        {admin && (
          <Link className="btn btn--ghost btn--sm" to={ADMIN_PATH} onClick={close}>
            {t('panels.admin')}
          </Link>
        )}
        {president && (
          <Link className="btn btn--ghost btn--sm" to={PRESIDENT_PATH} onClick={close}>
            {t('panels.president')}
          </Link>
        )}
      </p>
    </section>
  )
}

function AccountMenu({ me, signOut }: { me: Me; signOut: () => Promise<boolean> }) {
  const { t } = useTranslation('auth')
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const { name, avatarUrl } = me.user

  async function handleSignOut() {
    if (busy) return
    setBusy(true)
    setFailed(false)
    const ok = await signOut() // on success this menu unmounts
    if (!ok) {
      setBusy(false)
      setFailed(true)
    }
  }

  return (
    <>
      <button
        className="signin"
        type="button"
        aria-haspopup="dialog"
        aria-label={t('accountOf', { name })}
        onClick={() => setOpen(true)}
      >
        <span className="signin__item signin__item--account">
          <img className="signin__avatar" src={avatarUrl} alt="" referrerPolicy="no-referrer" />
          <span className="signin__name hide-below-md">{name}</span>
        </span>
      </button>
      <Dialog open={open} onClose={() => setOpen(false)} title={t('account')}>
        <p className="account-text account-who">
          <img className="account-avatar" src={avatarUrl} alt="" referrerPolicy="no-referrer" />
          {t('signedInAs', { name })}
        </p>
        <AccountPlayer player={me.player} close={() => setOpen(false)} />
        <AccountPanels me={me} close={() => setOpen(false)} />
        {failed && (
          <p className="field__error account-error" role="alert">
            {t('signOutFailed')}
          </p>
        )}
        <div className="dialog__actions">
          <button className="btn btn--primary" type="button" aria-busy={busy} onClick={handleSignOut}>
            {t('signOut')}
          </button>
          <button className="btn btn--ghost" type="button" onClick={() => setOpen(false)}>
            {t('close')}
          </button>
        </div>
      </Dialog>
    </>
  )
}

// Shows why the last sign-in failed, once: the code leaves the URL.
function SignInFailed() {
  const { t } = useTranslation('auth')
  const [params, setParams] = useSearchParams()
  const [error, setError] = useState(() => signInError(params.get('authError')))

  useEffect(() => {
    if (!params.has('authError')) return
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        next.delete('authError')
        return next
      },
      { replace: true },
    )
  }, [params, setParams])

  if (error === null) return null
  return (
    <Dialog open onClose={() => setError(null)} title={t('signInFailed')}>
      <p className="account-text">{t(`errors.${error}`)}</p>
      <div className="dialog__actions">
        <a className="btn btn--primary" href={SIGN_IN_URL}>
          {t('state.retry', { ns: 'translation' })}
        </a>
        <button className="btn btn--ghost" type="button" onClick={() => setError(null)}>
          {t('close')}
        </button>
      </div>
    </Dialog>
  )
}

// Native modal <dialog>, rendered under <body> so it sits outside the nav landmark.
function Dialog({
  open,
  onClose,
  title,
  children,
}: {
  open: boolean
  onClose: () => void
  title: string
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const titleId = useId()

  useEffect(() => {
    const dialog = ref.current
    if (!dialog) return
    if (open && !dialog.open) dialog.showModal()
    if (!open && dialog.open) dialog.close()
  }, [open])

  return createPortal(
    <dialog ref={ref} className="dialog" aria-labelledby={titleId} onClose={onClose}>
      <h2 className="dialog__title" id={titleId}>
        {title}
      </h2>
      {children}
    </dialog>,
    document.body,
  )
}
