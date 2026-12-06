import { type ReactNode, useEffect, useLayoutEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation, useSearchParams } from 'react-router'
import { DiscordMark } from '../auth/DiscordMark'
import { type Me, rememberSignInPage, SIGN_IN_URL, useMe } from '../auth/useMe'
import { Footer } from '../components/Footer'
import { Nav } from '../components/Nav'
import { ErrorState } from '../players/ErrorState'
import { useRequests } from './api'
import { ClaimFlow } from './ClaimFlow'
import { FreeAgentFlow } from './FreeAgentFlow'
import { JoinTour } from './JoinTour'
import { PathTile } from './PathTile'
import { FLOW_ID, type JoinPathKey, PATH_KEYS, PATHS, PLAYER_PARAM, VIA_PARAM } from './paths'
import { RequestList } from './RequestList'
import { TeamFlow } from './TeamFlow'
import './join.css'

// The join page (/participar): claim your player, join as a free agent or
// apply with a team, and follow your requests.
export default function JoinPage() {
  const { t } = useTranslation('join')
  const [me] = useMe()
  const [params] = useSearchParams()
  const chosen = PATH_KEYS.find((key) => PATHS[key] === params.get(VIA_PARAM))
  const playerParam = Number(params.get(PLAYER_PARAM))
  const preselect = Number.isSafeInteger(playerParam) && playerParam > 0 ? playerParam : null

  let body: ReactNode
  if (me.status === 'signedIn') body = <SignedIn me={me.me} chosen={chosen} preselect={preselect} />
  else
    body = (
      <>
        <Paths chosen={chosen} />
        {me.status === 'loading' ? <FlowSkeleton /> : <SignInGate available={me.status === 'signedOut'} />}
      </>
    )

  return (
    <>
      <Nav />
      <main className="container join-page">
        <header>
          <h1 className="section__title">{t('title')}</h1>
          <p className="section__sub">{t('sub')}</p>
        </header>
        <JoinTour />
        {body}
      </main>
      <Footer />
    </>
  )
}

// The three entry tiles; the chosen one leads to the flow below it.
function Paths({ chosen }: { chosen: JoinPathKey | undefined }) {
  const { t } = useTranslation('join')
  return (
    <nav aria-label={t('paths.label')}>
      <ul className="join-paths">
        {PATH_KEYS.map((key) => (
          <li key={key}>
            <PathTile path={key} current={key === chosen} />
          </li>
        ))}
      </ul>
    </nav>
  )
}

// The chosen flow, under its title; a link to it (#pedido) scrolls it into
// view, so a phone lands on the form.
function Flow({ title, children }: { title: string; children: ReactNode }) {
  const { hash } = useLocation()
  const ref = useRef<HTMLElement>(null)

  // A tile or a link to a flow brings it into view.
  useLayoutEffect(() => {
    if (hash === `#${FLOW_ID}`) ref.current?.scrollIntoView({ block: 'start' })
  }, [hash, title])

  return (
    <section ref={ref} className="join-flow" id={FLOW_ID} aria-labelledby={`${FLOW_ID}-title`}>
      <h2 className="join-flow__title" id={`${FLOW_ID}-title`}>
        {title}
      </h2>
      {children}
    </section>
  )
}

function SignedIn({ me, chosen, preselect }: { me: Me; chosen: JoinPathKey | undefined; preselect: number | null }) {
  const { t } = useTranslation('join')
  const [state, reload] = useRequests()
  const [, setParams] = useSearchParams()
  const claimPending = state.status === 'ready' && state.requests.claims.some((c) => c.status === 'pending')

  // Back with a claim to prove and no flow chosen: that flow, in the URL, so
  // it stays once the claim is decided or cancelled.
  useEffect(() => {
    if (!chosen && claimPending) setParams({ [VIA_PARAM]: PATHS.claim }, { replace: true })
  }, [chosen, claimPending, setParams])

  if (state.status === 'loading')
    return (
      <>
        <Paths chosen={chosen} />
        <FlowSkeleton />
      </>
    )
  if (state.status === 'error')
    return (
      <>
        <Paths chosen={chosen} />
        <ErrorState message={t(`errors.${state.code}`)} retry={reload} />
      </>
    )

  const { requests } = state
  const shown = chosen ?? (claimPending ? 'claim' : undefined)

  return (
    <>
      <RequestList requests={requests} linked={me.player?.id ?? null} />
      <Paths chosen={shown} />
      {shown ? (
        <Flow title={t(`paths.${shown}.title`)}>
          {shown === 'claim' && <ClaimFlow me={me} requests={requests} reload={reload} preselect={preselect} />}
          {shown === 'freeAgent' && <FreeAgentFlow me={me} requests={requests} reload={reload} />}
          {shown === 'team' && <TeamFlow requests={requests} reload={reload} />}
        </Flow>
      ) : (
        <p className="join-hint">{t('choose')}</p>
      )}
    </>
  )
}

// Signed out, every way in starts with Discord.
function SignInGate({ available }: { available: boolean }) {
  const { t } = useTranslation(['join', 'auth'])
  return (
    <section className="card join-gate" aria-labelledby="join-gate-title">
      <h2 className="join-flow__title" id="join-gate-title">
        {t('gate.title')}
      </h2>
      <p className="join-text">{t('gate.body')}</p>
      {available ? (
        <a className="btn btn--primary" href={SIGN_IN_URL} onClick={rememberSignInPage}>
          <DiscordMark />
          {t('signIn', { ns: 'auth' })}
        </a>
      ) : (
        <p className="notice notice--warning" role="alert">
          {t('gate.unavailable')}
        </p>
      )}
    </section>
  )
}

// While the account or the requests load: the flow's shape.
function FlowSkeleton() {
  const { t } = useTranslation()
  return (
    <div className="join-skeleton" aria-busy="true">
      <span className="skeleton skeleton--title" aria-hidden="true" />
      <span className="skeleton" aria-hidden="true" />
      <span className="skeleton skeleton--short" aria-hidden="true" />
      <span className="sr-only" role="status">
        {t('state.loading')}
      </span>
    </div>
  )
}
