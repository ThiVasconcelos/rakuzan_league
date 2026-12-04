import { type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import './auth.css'
import { type Me, SIGN_IN_URL, useMe } from './useMe'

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
    <a className="btn btn--primary btn--sm account-signin" href={SIGN_IN_URL}>
      <svg
        className="account-icon"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={2}
        strokeLinecap="round"
        aria-hidden="true"
        focusable="false"
      >
        <circle cx="12" cy="8" r="4" />
        <path d="M4 21a8 8 0 0 1 16 0" />
      </svg>
      <span className="sr-only-below-md">{t('signIn')}</span>
    </a>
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
        className="btn btn--ghost btn--sm account-button"
        type="button"
        aria-haspopup="dialog"
        aria-label={t('accountOf', { name })}
        onClick={() => setOpen(true)}
      >
        <img className="account-avatar" src={avatarUrl} alt="" referrerPolicy="no-referrer" />
        <span className="hide-below-md account-name">{name}</span>
      </button>
      <Dialog open={open} onClose={() => setOpen(false)} title={t('account')}>
        <p className="account-text account-who">
          <img className="account-avatar" src={avatarUrl} alt="" referrerPolicy="no-referrer" />
          {t('signedInAs', { name })}
        </p>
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
          {t('retry')}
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
