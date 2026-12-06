import { type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useWhen } from '../join/api'
import { matching, type PlayerSummary, usePlayers } from '../players/api'
import { playerPath } from '../players/card'
import { useAction } from './action'
import { admin, type Member } from './api'
import { ActionStatus } from './Panel'

interface Props {
  members: Member[] // everyone who signed in (GET /api/admin/admins)
  me: number // the viewer's user id
  timeZone: string // the season's, for dates
  reload: () => Promise<void>
}

type Verb = 'grant' | 'revoke' | 'unlink' | 'link'

// Each write a row offers: its button, the question it asks first, the
// confirm's variant, and what it says once done.
const VERBS = {
  grant: {
    button: 'admins.grant',
    label: 'admins.grantLabel',
    ask: 'admins.confirmGrant',
    variant: 'btn--primary',
    confirm: 'btn--primary',
    done: 'admins.granted',
  },
  revoke: {
    button: 'admins.revoke',
    label: 'admins.revokeLabel',
    ask: 'admins.confirmRevoke',
    variant: 'btn--danger',
    confirm: 'btn--danger',
    done: 'admins.revoked',
  },
  unlink: {
    button: 'roster.unlink',
    label: 'roster.unlinkOf',
    ask: 'admins.confirmUnlink',
    variant: 'btn--ghost',
    confirm: 'btn--danger',
    done: 'roster.unlinked',
  },
  // The admin links a user to a player with no claim from them (the user,
  // 2026-12-06); the question holds a picker of the season's free players.
  link: {
    button: 'admins.link',
    label: 'admins.linkLabel',
    ask: 'admins.confirmLink',
    variant: 'btn--ghost',
    confirm: 'btn--primary',
    done: 'admins.linked',
  },
} as const

// Every linked user is listed here, so this is where any of them is
// unlinked — a free agent or a player off every roster included
// (docs/league_rules.md, Linking a Discord account to a player).
const unlinkable = (m: Member): Verb[] => (m.player ? ['unlink'] : ['link'])

// The admins, and everyone else who signed in, to grant (design-manual →
// Panels, Admins); anyone linked to a player can be unlinked. Root admins
// come from the server and are only shown; any admin grants and revokes
// the rest (docs/auth.md, Roles).
export function Admins({ members, me, timeZone, reload }: Props) {
  const { t } = useTranslation('admin')
  const id = useId()
  const when = useWhen(timeZone)
  const [query, setQuery] = useState('')
  const [action, run] = useAction()
  const [list] = usePlayers()
  // The players an admin may link someone to: the season's, claimed by no one.
  const free = list.status === 'ready' ? list.value.players.filter((p) => !p.linked) : []

  const admins = members.filter((m) => m.admin)
  // matching reads a nickname and a Riot ID: here the Discord name and the
  // linked player's nickname.
  const others = matching(
    members.filter((m) => !m.admin).map((m) => ({ ...m, nickname: m.name, riotId: m.player?.nickname ?? null })),
    query,
  )
  const anyone = members.some((m) => !m.admin)

  // Refused or not, the list reloads while the write is still busy:
  // another admin may have got there first.
  const write = (m: Member) => (verb: Verb, playerId?: number) =>
    run(
      verb,
      async () => {
        try {
          if (verb === 'unlink') await (m.player && admin.unlink(m.player.id))
          else if (verb === 'link') await (playerId !== undefined && admin.link(playerId, m.id))
          else await admin[verb](m.id)
        } finally {
          await reload()
        }
      },
      t(VERBS[verb].done, { name: m.name, nickname: m.player?.nickname ?? free.find((p) => p.id === playerId)?.nickname }),
    )
  const player = (m: Member) =>
    m.player ? (
      <>
        {t('admins.player')}{' '}
        <Link className="text-link" to={playerPath(m.player)}>
          {m.player.nickname}
        </Link>
      </>
    ) : (
      t('admins.noPlayer')
    )

  return (
    <div className="panel-stack">
      <div>
        <p className="text-muted">{t('admins.intro')}</p>
        <ActionStatus action={action} />
      </div>
      <section className="queue-group" aria-labelledby={`${id}current`}>
        <h2 className="queue-group__title" id={`${id}current`}>
          {t('admins.current')} <span className="chip">{admins.length}</span>
        </h2>
        <ul className="request-list">
          {admins.map((m) => {
            const own = m.id === me
            return (
              <MemberRow
                key={m.id}
                member={m}
                meta={
                  m.admin === 'root'
                    ? [t('admins.rootNote'), player(m)]
                    : [m.grant && t('admins.grantedBy', { name: m.grant.by.name, date: when(m.grant.at) }), player(m)]
                }
                chips={
                  <>
                    {own && <span className="chip chip--gold">{t('admins.you')}</span>}{' '}
                    {m.admin === 'root' && <span className="chip chip--accent">{t('admins.root')}</span>}
                  </>
                }
                verbs={[...unlinkable(m), ...(m.admin === 'granted' && !own ? (['revoke'] as const) : [])]}
                note={m.admin === 'granted' && own ? t('admins.ownNote') : undefined}
                players={free}
                action={action}
                write={write(m)}
              />
            )
          })}
        </ul>
      </section>
      <section className="queue-group" aria-labelledby={`${id}add`}>
        <h2 className="queue-group__title" id={`${id}add`}>
          {t('admins.add')}
        </h2>
        <p className="text-muted">{t('admins.addNote')}</p>
        {anyone ? (
          <>
            <div className="field admins-search">
              <label className="field__label" htmlFor={`${id}search`}>
                {t('admins.search')}
              </label>
              <input
                id={`${id}search`}
                className="input"
                type="search"
                autoComplete="off"
                value={query}
                onChange={(event) => setQuery(event.target.value)}
              />
            </div>
            {others.length === 0 ? (
              <p className="text-muted" role="status">
                {t('admins.noMatch', { query: query.trim() })}
              </p>
            ) : (
              <ul className="request-list">
                {others.map((m) => (
                  <MemberRow
                    key={m.id}
                    member={m}
                    meta={[player(m), t('admins.lastSeen', { date: when(m.lastLoginAt) })]}
                    verbs={[...unlinkable(m), 'grant']}
                    players={free}
                    action={action}
                    write={write(m)}
                  />
                ))}
              </ul>
            )}
          </>
        ) : (
          <p className="text-muted">{t('admins.nobody')}</p>
        )}
      </section>
    </div>
  )
}

interface RowProps {
  member: Member
  meta: ReactNode[] // shown joined by " · "; falsy parts are left out
  chips?: ReactNode
  note?: string // beside the buttons
  verbs: Verb[] // the writes the row offers, in order
  players: PlayerSummary[] // the season's unclaimed players, for a link
  action: { busy: string | null }
  write: (verb: Verb, playerId?: number) => Promise<boolean> // whether it went through
}

// One person: avatar, name, what we know, and the writes it offers. A
// write asks first, in the row: Confirm or Cancel take the buttons' place.
function MemberRow({ member, meta, chips, note, verbs, players, action, write }: RowProps) {
  const { t } = useTranslation('admin')
  const id = useId()
  const [asking, setAsking] = useState<Verb | null>(null)
  const [chosen, setChosen] = useState('')
  const confirm = useRef<HTMLButtonElement>(null)
  const openers = useRef<Partial<Record<Verb, HTMLButtonElement | null>>>({})
  const asked = useRef<Verb | null>(null)
  // Focus goes back to the button once the question closes, or to the
  // row's other one when that write took the button away (an unlink).
  useEffect(() => {
    if (asking) confirm.current?.focus()
    else if (asked.current) (openers.current[asked.current] ?? Object.values(openers.current).find(Boolean))?.focus()
    asked.current = asking
  }, [asking])

  const parts = meta.filter(Boolean)
  const names = { name: member.name, nickname: member.player?.nickname }
  return (
    <li className="request">
      <img className="request__avatar" src={member.avatarUrl} alt="" width={36} height={36} loading="lazy" />
      <div className="request__body">
        <p className="request__title">
          {member.name} {chips}
        </p>
        <p className="request__meta">
          {parts.map((part, i) => (
            <span key={i}>
              {i > 0 && ' · '}
              {part}
            </span>
          ))}
        </p>
        {asking && (
          <p className="request__title" id={`${id}question`}>
            {t(VERBS[asking].ask, names)}
          </p>
        )}
        {asking === 'unlink' && (
          <p className="request__meta" id={`${id}what`}>
            {t('roster.unlinkWhat', names)}
          </p>
        )}
        {asking === 'link' && (
          <div className="field admins-pick">
            <label className="field__label" htmlFor={`${id}player`}>
              {t('admins.linkPick')}
            </label>
            <select id={`${id}player`} className="input" value={chosen} onChange={(event) => setChosen(event.target.value)}>
              <option value="">{t('admins.linkChoose')}</option>
              {players.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.nickname}
                  {p.team ? ` · ${p.team.tag}` : ` · ${t('admins.linkFreeAgent')}`}
                </option>
              ))}
            </select>
            <span className="field__hint">{t('admins.linkWhat', names)}</span>
          </div>
        )}
      </div>
      {note && <p className="request__meta request__action">{note}</p>}
      {asking ? (
        <div
          className="request__action panel-actions"
          onKeyDown={(event) => {
            if (event.key !== 'Escape') return
            event.preventDefault()
            setAsking(null)
          }}
        >
          <button
            ref={confirm}
            className={`btn ${VERBS[asking].confirm} btn--sm`}
            type="button"
            aria-describedby={asking === 'unlink' ? `${id}question ${id}what` : `${id}question`}
            aria-busy={action.busy === asking}
            disabled={action.busy !== null || (asking === 'link' && chosen === '')}
            onClick={async () => {
              // An unlink or a link closes either way: the row has reloaded.
              if ((await write(asking, asking === 'link' ? Number(chosen) : undefined)) || asking !== 'grant') {
                setAsking(null)
                setChosen('')
              }
            }}
          >
            {t('admins.confirm')}
          </button>
          <button className="btn btn--ghost btn--sm" type="button" onClick={() => setAsking(null)}>
            {t('cancel')}
          </button>
        </div>
      ) : (
        verbs.length > 0 && (
          <div className="request__action panel-actions">
            {verbs.map((verb) => (
              <button
                key={verb}
                ref={(button) => {
                  openers.current[verb] = button
                }}
                className={`btn ${VERBS[verb].variant} btn--sm`}
                type="button"
                aria-label={t(VERBS[verb].label, names)}
                disabled={action.busy !== null}
                onClick={() => setAsking(verb)}
              >
                {t(VERBS[verb].button)}
              </button>
            ))}
          </div>
        )
      )}
    </li>
  )
}
