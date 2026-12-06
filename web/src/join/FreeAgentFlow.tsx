import { type FormEvent, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Me } from '../auth/useMe'
import { FREE_AGENTS, TAB_PARAM } from '../players/card'
import { PLAYERS_PATH } from '../routes'
import { drawFreeAgentIcon, type ErrorCode, errorOf, type FreeAgent, registerFreeAgent, type Requests, useWhen, verifyFreeAgent } from './api'
import { IconCheck } from './ClaimFlow'
import { flowLink } from './paths'
import { StatusChip } from './RequestList'
import { TextField } from './TextField'

// Refusals that are about one field; the rest show under the form.
const NICKNAME_ERRORS: ErrorCode[] = ['invalid_nickname', 'nickname_taken']
const RIOT_ID_ERRORS: ErrorCode[] = [
  'invalid_riot_id',
  'riot_id_not_found',
  'riot_account_not_br',
  'riot_id_taken',
  'player_rostered',
]

// "Quero jogar" (docs/league_rules.md, Player registration): the nickname
// the site shows and a BR Riot ID, pending an admin; then its status. An
// approved registration is the user's while they stay linked to its player:
// once an admin unlinks them, they may claim it back or register again.
export function FreeAgentFlow({ me, requests, reload }: { me: Me; requests: Requests; reload: () => void }) {
  const { t } = useTranslation('join')
  const registration = requests.freeAgent
  const approved = registration?.status === 'approved' || registration?.status === 'signed'
  const unlinked = approved && me.player?.id !== registration.player.id

  if (registration && (registration.status === 'pending' || (approved && !unlinked)))
    return <Registration registration={registration} timeZone={requests.timezone} reload={reload} />
  if (me.player) return <p className="notice">{t('freeAgent.linked', { nickname: me.player.nickname })}</p>
  if (requests.claims.some((c) => c.status === 'pending'))
    return (
      <p className="notice">
        {t('freeAgent.claimPending')}{' '}
        <Link className="text-link" to={flowLink('claim')}>
          {t('freeAgent.toClaim')}
        </Link>
      </p>
    )
  return (
    <>
      {unlinked && (
        <p className="notice">
          {t('freeAgent.unlinked', { nickname: registration.player.nickname })}{' '}
          <Link className="text-link" to={flowLink('claim', registration.player.id)}>
            {t('freeAgent.claimBack', { nickname: registration.player.nickname })}
          </Link>
        </p>
      )}
      <FreeAgentForm again={registration?.status === 'rejected'} onSent={reload} />
    </>
  )
}

// The registration as the admin sees it, and what happens next.
function Registration({ registration, timeZone, reload }: { registration: FreeAgent; timeZone: string; reload: () => void }) {
  const { t } = useTranslation('join')
  const when = useWhen(timeZone)
  const proveTitle = useId()
  const { player, status } = registration
  return (
    <div className="card join-card">
      <header className="join-card__head">
        <h3 className="join-card__title">{player.nickname}</h3>
        {player.riotId && <p className="join-card__meta">{player.riotId}</p>}
      </header>
      <p className="join-status">
        <StatusChip status={status} />
        <span>{t('requests.sent', { date: when(registration.createdAt) })}</span>
      </p>
      <p className="join-text">{t(`freeAgent.status.${status === 'signed' || status === 'approved' ? status : 'pending'}`)}</p>
      {status === 'pending' && (
        <section className="claim-way" aria-labelledby={proveTitle}>
          <h4 className="claim-way__title" id={proveTitle}>
            {t('freeAgent.prove.title')}
          </h4>
          {registration.proven ? (
            <p className="notice notice--success" role="status">
              {t('freeAgent.proven')}
            </p>
          ) : registration.iconCheck ? (
            <IconCheck
              icon={registration.icon}
              intro={t('freeAgent.prove.body')}
              draw={drawFreeAgentIcon}
              verify={async () => {
                await verifyFreeAgent()
                reload()
              }}
              reload={reload}
            />
          ) : (
            <p className="join-text">{t('freeAgent.prove.unavailable')}</p>
          )}
        </section>
      )}
      {status !== 'pending' && (
        <div className="join-actions">
          <Link className="btn btn--primary" to={`${PLAYERS_PATH}/${player.id}`}>
            {t('claim.done.page')}
          </Link>
          {/* A signed player has left the board. */}
          {status === 'approved' && (
            <Link className="btn btn--ghost" to={`${PLAYERS_PATH}?${TAB_PARAM}=${FREE_AGENTS}`}>
              {t('freeAgent.board')}
            </Link>
          )}
        </div>
      )}
    </div>
  )
}

function FreeAgentForm({ again, onSent }: { again: boolean; onSent: () => void }) {
  const { t } = useTranslation('join')
  const id = useId()
  const [nickname, setNickname] = useState('')
  const [riotId, setRiotId] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<ErrorCode | null>(null)

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (busy) return
    setBusy(true)
    setError(null)
    try {
      await registerFreeAgent(nickname, riotId)
      onSent() // the requests reload with the registration pending
    } catch (err) {
      setError(errorOf(err).code)
      setBusy(false)
    }
  }

  const errorIn = (codes: ErrorCode[]) => (error && codes.includes(error) ? t(`errors.${error}`) : null)
  const formError = error && !NICKNAME_ERRORS.includes(error) && !RIOT_ID_ERRORS.includes(error) ? error : null

  return (
    <form className="join-form" onSubmit={submit} noValidate>
      {again && <p className="notice">{t('freeAgent.again')}</p>}
      <p className="join-text">{t('freeAgent.intro')}</p>
      <div className="join-fields">
        <TextField
          id={`${id}-nickname`}
          label={t('freeAgent.nickname.label')}
          hint={t('freeAgent.nickname.hint')}
          error={errorIn(NICKNAME_ERRORS)}
          value={nickname}
          onChange={setNickname}
          autoComplete="nickname"
          required
        />
        <TextField
          id={`${id}-riot`}
          label={t('freeAgent.riotId.label')}
          hint={t('freeAgent.riotId.hint')}
          error={errorIn(RIOT_ID_ERRORS)}
          value={riotId}
          onChange={setRiotId}
          placeholder={t('freeAgent.riotId.placeholder')}
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          required
        />
      </div>
      {formError && (
        <p className="field__error" role="alert">
          {t(`errors.${formError}`)}
        </p>
      )}
      <div className="join-actions">
        <button className="btn btn--primary" type="submit" aria-busy={busy}>
          {t('freeAgent.submit')}
        </button>
      </div>
    </form>
  )
}
