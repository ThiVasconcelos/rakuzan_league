import { type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useWhen } from '../join/api'
import { matching } from '../players/api'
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

type Verb = 'grant' | 'revoke' | 'unlink'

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
} as const

// Every linked user is listed here, so this is where any of them is
// unlinked — a free agent or a player off every roster included
// (docs/league_rules.md, Linking a Discord account to a player).
const unlinkable = (m: Member): Verb[] => (m.player ? ['unlink'] : [])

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
  const write = (m: Member) => (verb: Verb) =>
    run(
      verb,
      async () => {
        try {
          await (verb === 'unlink' ? m.player && admin.unlink(m.player.id) : admin[verb](m.id))
        } finally {
          await reload()
        }
      },
      t(VERBS[verb].done, { name: m.name, nickname: m.player?.nickname }),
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
  action: { busy: string | null }
  write: (verb: Verb) => Promise<boolean> // whether it went through
}

// One person: avatar, name, what we know, and the writes it offers. A
// write asks first, in the row: Confirm or Cancel take the buttons' place.
function MemberRow({ member, meta, chips, note, verbs, action, write }: RowProps) {
  const { t } = useTranslation('admin')
  const id = useId()
  const [asking, setAsking] = useState<Verb | null>(null)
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
            disabled={action.busy !== null}
            onClick={async () => {
              // An unlink closes either way: the row has reloaded.
              if ((await write(asking)) || asking === 'unlink') setAsking(null)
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
