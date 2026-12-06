import { type CSSProperties, type Ref, useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { serverNow } from '../api'
import { type Me, refreshMe } from '../auth/useMe'
import { Icon } from '../components/Icon'
import { formatNumber } from '../format'
import { byTeam, matching, type PlayerSummary, usePlayers } from '../players/api'
import { profileIcon } from '../players/card'
import { ErrorState } from '../players/ErrorState'
import { PLAYERS_PATH } from '../routes'
import { teamStyle } from '../season'
import { TextField } from './TextField'
import {
  cancelClaim,
  type Challenge,
  type Claim,
  createClaim,
  drawIcon,
  type ErrorCode,
  errorOf,
  type Requests,
  useWhen,
  verifyClaim,
} from './api'
import { flowLink } from './paths'
import { StatusChip } from './RequestList'
import { tagStyle } from './teamColor'

interface Props {
  me: Me
  requests: Requests
  reload: () => void
  preselect: number | null // ?jogador=
}

// "Sou eu" (docs/league_rules.md, Linking a Discord account to a player):
// pick your player from the rosters or the free agents, then prove it with
// the profile icon or wait for an admin. Once linked, only an admin unlinks.
export function ClaimFlow({ me, requests, reload, preselect }: Props) {
  const { t } = useTranslation('join')
  const [verified, setVerified] = useState<Claim | null>(null)
  const pending = requests.claims.find((c) => c.status === 'pending')

  if (verified) return <ClaimDone nickname={verified.player.nickname} playerId={verified.player.id} />
  if (me.player)
    return (
      <div className="join-done">
        <p className="notice join-linked">
          <strong className="notice__title">{t('claim.linked', { nickname: me.player.nickname })}</strong>
          {t('claim.switch')}
        </p>
        <Link className="btn btn--ghost" to={`${PLAYERS_PATH}/${me.player.id}-${me.player.slug}`}>
          {t('claim.done.page')}
        </Link>
      </div>
    )
  if (pending)
    return (
      <ClaimPanel
        key={pending.id}
        claim={pending}
        timeZone={requests.timezone}
        reload={reload}
        onVerified={(claim) => {
          setVerified(claim)
          reload()
          void refreshMe() // the account now has a player
        }}
      />
    )
  if (requests.freeAgent?.status === 'pending') return <p className="notice">{t('claim.freeAgentPending')}</p>
  return <ClaimPicker preselect={preselect} onCreated={reload} />
}

function ClaimDone({ nickname, playerId }: { nickname: string; playerId: number }) {
  const { t } = useTranslation('join')
  return (
    <div className="join-done">
      <p className="notice notice--success" role="status">
        <strong className="notice__title">{t('claim.done.title', { nickname })}</strong>
        {t('claim.done.body')}
      </p>
      <Link className="btn btn--primary" to={`${PLAYERS_PATH}/${playerId}`}>
        {t('claim.done.page')}
      </Link>
    </div>
  )
}

// The players of the season no one has claimed — by team, then the free
// agents — searchable; picking one asks to confirm before the claim is
// sent.
function ClaimPicker({ preselect, onCreated }: { preselect: number | null; onCreated: () => void }) {
  const { t } = useTranslation('join')
  const [state, retry] = usePlayers()
  const [query, setQuery] = useState('')
  const [chosenId, setChosenId] = useState(preselect)
  const search = useRef<HTMLInputElement>(null)
  const back = useRef(false)

  // Back from the confirmation: the search again.
  useEffect(() => {
    if (chosenId === null && back.current) search.current?.focus()
  }, [chosenId])

  if (state.status === 'error') return <ErrorState code={state.code} retry={retry} />
  if (state.status === 'loading')
    return (
      <ul className="players-grid" aria-busy="true">
        {Array.from({ length: 6 }, (_, i) => (
          <li key={i} className="skeleton claim-pick__skeleton" aria-hidden="true" />
        ))}
      </ul>
    )

  const free = state.value.players.filter((p) => !p.linked)
  const chosen = free.find((p) => p.id === chosenId)
  if (chosen)
    return (
      <ClaimConfirm
        player={chosen}
        onCreated={onCreated}
        onBack={() => {
          back.current = true
          setChosenId(null)
        }}
      />
    )

  const found = matching(free, query)
  const freeAgents = found.filter((p) => !p.team)
  const groups = [
    ...byTeam(state.value.teams, found, true).map(({ team, players }) => ({
      key: team.id,
      tag: team.tag,
      style: teamStyle(team),
      title: team.name,
      players,
    })),
    ...(freeAgents.length > 0
      ? [{ key: 0, tag: t('requests.freeAgentTag'), style: undefined, title: t('claim.freeAgents'), players: freeAgents }]
      : []),
  ]
  return (
    <>
      <p className="join-text">{t('claim.intro')}</p>
      <label className="field join-search">
        <span className="field__label">{t('claim.search.label')}</span>
        <input
          ref={search}
          className="input"
          type="search"
          value={query}
          placeholder={t('claim.search.placeholder')}
          autoComplete="off"
          onChange={(event) => setQuery(event.target.value)}
        />
      </label>
      {groups.length > 0 ? (
        <div className="claim-pick">
          {groups.map(({ key, tag, style, title, players }) => (
            <section key={key} aria-labelledby={`claim-team-${key}`}>
              <h3 className="claim-pick__team" id={`claim-team-${key}`}>
                <span className="tag" style={style} aria-hidden="true">
                  {tag}
                </span>
                {title}
              </h3>
              <ul className="players-grid">
                {players.map((p) => (
                  <li key={p.id}>
                    <button type="button" className="claim-pick__option" onClick={() => setChosenId(p.id)}>
                      <span className="claim-pick__name">{p.nickname}</span>
                      <span className="claim-pick__riot">{p.riotId ?? t('claim.noRiotId')}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      ) : (
        <p className="join-hint" role="status">
          {query ? t('claim.search.empty', { query }) : t('claim.allTaken')}
        </p>
      )}
      <p className="join-hint">
        {t('claim.missing')}{' '}
        <Link className="text-link" to={flowLink('freeAgent')}>
          {t('claim.missingLink')}
        </Link>
      </p>
    </>
  )
}

// "É você?": the chosen player in full, and the claim's button.
function ClaimConfirm({ player, onCreated, onBack }: { player: PlayerSummary; onCreated: () => void; onBack: () => void }) {
  const riotField = useId()
  const [riotId, setRiotId] = useState('')
  const { t } = useTranslation('join')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<ErrorCode | null>(null)
  const title = useRef<HTMLHeadingElement>(null)

  useEffect(() => {
    title.current?.focus()
  }, [])

  async function confirm() {
    setBusy(true)
    setError(null)
    try {
      await createClaim(player.id, player.riotId === null ? riotId.trim() : '')
      onCreated() // the requests reload with the claim pending
    } catch (err) {
      setError(errorOf(err).code)
      setBusy(false)
    }
  }

  return (
    <div className="card join-card">
      <PlayerHead
        tag={player.team?.tag ?? t('requests.freeAgentTag')}
        style={player.team ? teamStyle(player.team) : undefined}
        title={t('claim.confirm.title', { nickname: player.nickname })}
        meta={`${player.riotId ?? t('claim.noRiotId')} · ${player.team?.name ?? t('claim.freeAgent')}`}
        titleRef={title}
      />
      <p className="join-text">{t('claim.confirm.body')}</p>
      {player.riotId === null && (
        <TextField
          id={riotField}
          label={t('claim.riotId.label')}
          value={riotId}
          onChange={setRiotId}
          hint={t('claim.riotId.hint', { nickname: player.nickname })}
          placeholder={t('freeAgent.riotId.placeholder')}
          required
          autoComplete="off"
          spellCheck={false}
        />
      )}
      {error && (
        <p className="field__error" role="alert">
          {t(`errors.${error}`)}
        </p>
      )}
      <div className="join-actions">
        <button
          className="btn btn--primary"
          type="button"
          aria-busy={busy}
          disabled={player.riotId === null && riotId.trim() === ''}
          onClick={() => !busy && void confirm()}
        >
          {t('claim.confirm.yes')}
        </button>
        <button className="btn btn--ghost" type="button" onClick={onBack}>
          {t('claim.confirm.other')}
        </button>
      </div>
    </div>
  )
}

interface HeadProps {
  tag: string
  style: CSSProperties | undefined
  title: string
  meta: string
  titleRef?: Ref<HTMLHeadingElement>
}

// The player a claim is about: their team's large tag over a rule in the
// team color (the players page's group head).
function PlayerHead({ tag, style, title, meta, titleRef }: HeadProps) {
  return (
    <header className="players-group__head" style={style}>
      <span className="tag tag--lg" style={style} aria-hidden="true">
        {tag}
      </span>
      <div className="join-card__who">
        <h3 className="players-group__title" ref={titleRef} tabIndex={-1}>
          {title}
        </h3>
        <p className="players-group__meta">{meta}</p>
      </div>
    </header>
  )
}

// A pending claim: the two ways to finish it, and a way out.
interface PanelProps {
  claim: Claim
  timeZone: string
  reload: () => void
  onVerified: (claim: Claim) => void
}

function ClaimPanel({ claim, timeZone, reload, onVerified }: PanelProps) {
  const { t } = useTranslation('join')
  const when = useWhen(timeZone)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<ErrorCode | null>(null)
  const iconTitle = useId()
  const adminTitle = useId()
  const { player, team } = claim

  async function cancel() {
    setBusy(true)
    setError(null)
    try {
      await cancelClaim(claim.id)
      reload()
    } catch (err) {
      setError(errorOf(err).code)
      setBusy(false)
    }
  }

  return (
    <div className="card join-card">
      <PlayerHead
        tag={team?.tag ?? t('requests.freeAgentTag')}
        style={team ? tagStyle(team.color) : undefined}
        title={t('claim.pending.title', { nickname: player.nickname })}
        meta={`${player.riotId ?? t('claim.noRiotId')} · ${team?.name ?? t('claim.freeAgent')}`}
      />
      <p className="join-status">
        <StatusChip status={claim.status} />
        <span>{t('requests.sent', { date: when(claim.createdAt) })}</span>
      </p>
      <div className="claim-ways">
        <section className="claim-way" aria-labelledby={iconTitle}>
          <h4 className="claim-way__title" id={iconTitle}>
            {t(claim.iconLinks ? 'claim.ways.icon.title' : 'claim.ways.prove.title')}
          </h4>
          {claim.proven ? (
            <p className="notice notice--success" role="status">
              {t('claim.proven')}
            </p>
          ) : claim.iconCheck ? (
            <IconCheck
              icon={claim.icon}
              intro={t(claim.iconLinks ? 'claim.ways.icon.body' : 'claim.ways.prove.body')}
              draw={() => drawIcon(claim.id)}
              verify={async () => {
                const verified = await verifyClaim(claim.id)
                if (verified.status === 'approved') onVerified(verified)
                else reload() // proven, still pending the admin
              }}
              reload={reload}
            />
          ) : (
            <p className="join-text">
              {claim.requestedRiotId
                ? t('claim.noIconCheck.requested', { riotId: claim.requestedRiotId })
                : player.riotId === null
                  ? t('claim.noIconCheck.noRiotId', { nickname: player.nickname, team: team?.name ?? '' })
                  : t('claim.noIconCheck.notReady')}
            </p>
          )}
        </section>
        <section className="claim-way" aria-labelledby={adminTitle}>
          <h4 className="claim-way__title" id={adminTitle}>
            {t(claim.iconLinks ? 'claim.ways.admin.title' : 'claim.ways.admin.titleAfter')}
          </h4>
          <p className="join-text">{t(claim.iconLinks ? 'claim.ways.admin.body' : 'claim.ways.admin.bodyAfter')}</p>
        </section>
      </div>
      {error && (
        <p className="field__error" role="alert">
          {t(`errors.${error}`)}
        </p>
      )}
      <div className="join-actions">
        <button className="btn btn--danger btn--sm" type="button" aria-busy={busy} onClick={() => !busy && void cancel()}>
          {t('claim.pending.cancel')}
        </button>
      </div>
    </div>
  )
}

// Whole seconds left until deadline (epoch ms, the server's clock), ticking
// each second until it passes; 0 without one.
function useSecondsLeft(deadline: number | null): number {
  const [now, setNow] = useState(serverNow)
  useEffect(() => {
    if (deadline === null) return
    const tick = () => {
      const at = serverNow()
      setNow(at)
      if (at >= deadline) window.clearInterval(id)
    }
    const id = window.setInterval(tick, 1000)
    tick()
    return () => window.clearInterval(id)
  }, [deadline])
  return deadline === null ? 0 : Math.max(0, Math.ceil((deadline - now) / 1000))
}

type Action = 'draw' | 'verify'
// How long the icon check's buttons rest after a failed check.
const REST_MS = 4000

interface IconCheckProps {
  icon: Challenge | null // the live challenge, if any
  intro: string // what the check does here: links at once, or proves
  draw: () => Promise<Challenge>
  verify: () => Promise<void> // resolves on a match; the caller reloads or moves on
  reload: () => void
}

// The icon check: draw an icon, set it in the League client, verify. A
// claim's or a free agent registration's (docs/league_rules.md, Linking).
export function IconCheck({ icon, intro, draw: drawIcon, verify: verifyIcon, reload }: IconCheckProps) {
  const { t, i18n } = useTranslation('join')
  const [challenge, setChallenge] = useState<Challenge | null>(icon)
  const [busy, setBusy] = useState<Action | null>(null)
  const [outcome, setOutcome] = useState<{ code: ErrorCode; of: Action } | null>(null)
  // A failed check rests the buttons a moment: the icon takes a while to
  // show on Riot's side, and the user has 6 checks a minute (the user,
  // 2026-12-06: "deixando spammar clique").
  const [resting, setResting] = useState(false)
  const [broken, setBroken] = useState(false) // Data Dragon did not answer
  const left = useSecondsLeft(challenge ? Date.parse(challenge.expiresAt) : null)
  // The server's word on expiry wins over the countdown.
  const expired = outcome?.code === 'icon_challenge_expired'
  const live = challenge !== null && left > 0 && !expired

  async function draw() {
    setBusy('draw')
    setOutcome(null)
    try {
      setChallenge(await drawIcon())
      setBroken(false)
    } catch (err) {
      setOutcome({ code: errorOf(err).code, of: 'draw' })
    }
    setBusy(null)
  }

  async function verify() {
    setBusy('verify')
    setOutcome(null)
    try {
      await verifyIcon()
      return
    } catch (err) {
      const code = errorOf(err).code
      setOutcome({ code, of: 'verify' })
      if (code === 'not_pending') reload() // an admin decided meanwhile
      setResting(true)
      window.setTimeout(() => setResting(false), REST_MS)
    }
    setBusy(null)
  }

  const run = (action: () => Promise<void>) => () => {
    if (!busy) void action()
  }
  const held = busy !== null || resting
  const lng = i18n.language
  const minutes = formatNumber(Math.floor(left / 60), lng)
  const seconds = formatNumber(left % 60, lng, { minimumIntegerDigits: 2 })

  // Riot down: try the same action again.
  if (outcome?.code === 'riot_unavailable')
    return (
      <>
        <p className="notice notice--warning" role="alert">
          {t('claim.icon.unavailable')}
        </p>
        <div className="join-actions">
          <button
            className="btn btn--ghost btn--sm"
            type="button"
            aria-busy={busy !== null}
            disabled={held}
            onClick={run(outcome.of === 'draw' ? draw : verify)}
          >
            {t('claim.icon.retry')}
          </button>
        </div>
      </>
    )

  // An expired icon has its own notice below.
  const message = outcome && !expired && (
    <p className={outcome.code === 'icon_mismatch' ? 'notice notice--warning' : 'field__error'} role="alert">
      {t(`errors.${outcome.code}`)}
    </p>
  )

  if (!live)
    return (
      <>
        {challenge ? (
          <p className="notice notice--warning" role="status">
            {t('claim.icon.expired')}
          </p>
        ) : (
          <p className="join-text">{intro}</p>
        )}
        {message}
        <div className="join-actions">
          <button className="btn btn--primary" type="button" aria-busy={busy === 'draw'} onClick={run(draw)}>
            {challenge ? t('claim.icon.another') : t('claim.ways.icon.start')}
          </button>
        </div>
      </>
    )

  return (
    <div className="icon-check">
      <div className="icon-check__frame">
        <span aria-hidden="true">{formatNumber(challenge.iconId, lng)}</span>
        {!broken && (
          <img
            src={profileIcon(challenge.iconId)}
            alt={t('claim.icon.alt', { id: formatNumber(challenge.iconId, lng) })}
            onError={() => setBroken(true)}
          />
        )}
      </div>
      <div className="icon-check__body">
        <ol className="icon-check__steps">
          <li>{t('claim.icon.step1')}</li>
          <li>{t('claim.icon.step2', { id: formatNumber(challenge.iconId, lng) })}</li>
          <li>{t('claim.icon.step3')}</li>
        </ol>
        <p className="icon-check__timer" role="timer">
          <Icon name="clock" />
          {t('claim.icon.expiresIn', { time: `${minutes}:${seconds}` })}
        </p>
      </div>
      <div className="icon-check__actions">
        {message}
        <div className="join-actions">
          <button className="btn btn--primary" type="button" aria-busy={busy === 'verify'} disabled={held} onClick={run(verify)}>
            {t('claim.icon.verify')}
          </button>
          <button className="btn btn--ghost btn--sm" type="button" aria-busy={busy === 'draw'} disabled={held} onClick={run(draw)}>
            {t('claim.icon.another')}
          </button>
        </div>
      </div>
    </div>
  )
}
