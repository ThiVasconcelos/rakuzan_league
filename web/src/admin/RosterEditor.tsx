import { type FormEvent, useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { POSITIONS, type Position, type Team } from '../api'
import { Icon } from '../components/Icon'
import { TeamLink } from '../components/TeamTag'
import { formatNumber } from '../format'
import { TextField } from '../join/TextField'
import { PlayerAdminTools } from './PlayerAdminTools'
import { PlayerImageEditor } from './PlayerImageEditor'
import { PLAYERS_PATH } from '../routes'
import { admin, codeOf, type ErrorCode, type NewPlayer, type Positions, president, type Refreshed, type Release, type Roster, type RosterPlayer, type UserRef } from './api'
import { useAction } from './action'
import { ActionStatus } from './Panel'

type Mode = 'admin' | 'president'

interface Props {
  mode: Mode
  roster: Roster
  team: Team // the season's team: tag colors
  releases?: Release[] // the team's release requests (president mode)
  onSaved: () => Promise<void> // reloads the roster
}

const order = (p: RosterPlayer) => (p.position ? POSITIONS.indexOf(p.position) : POSITIONS.length)

// A team's roster in a panel (design-manual → Panels, Roster editor): the
// admin edits it outright; a president sets positions and sends players and
// Riot IDs for an admin to approve.
export function RosterEditor({ mode, roster, team, releases = [], onSaved }: Props) {
  const { t } = useTranslation('admin')
  const [moved, setMoved] = useState<Record<number, Position | ''>>({}) // positions not saved yet
  const [positionError, setPositionError] = useState<{ player: number; code: ErrorCode } | null>(null)
  const players = roster.players.toSorted((a, b) => order(a) - order(b) || a.nickname.localeCompare(b.nickname))
  const positionOf = (p: RosterPlayer): Position | '' => (p.id in moved ? moved[p.id] : (p.position ?? ''))

  // Optimistic: the selects show the new positions at once and go back if
  // the server refuses them. A starting position another player holds is a
  // swap: they take this player's old one, in the same write.
  async function move(player: RosterPlayer, position: Position | '') {
    const holder =
      position && position !== 'substitute' ? players.find((q) => q.id !== player.id && positionOf(q) === position) : undefined
    const change: Positions = { [player.id]: position, ...(holder && { [holder.id]: positionOf(player) }) }
    setMoved((m) => ({ ...m, ...change }))
    setPositionError(null)
    try {
      await (mode === 'admin' ? admin.positions(team.id, change) : president.positions(change))
      await onSaved()
    } catch (err) {
      setPositionError({ player: player.id, code: codeOf(err) })
    }
    setMoved((m) => Object.fromEntries(Object.entries(m).filter(([id]) => !(id in change))))
  }

  return (
    <section className="panel-team" id={`team-${team.tag.toLowerCase()}`} aria-labelledby={`team-${team.id}-title`}>
      <div className="panel-team__top">
        <h2 className="panel-team__head" id={`team-${team.id}-title`}>
          <TeamLink team={team} className="panel-team__link" />
          <span className="chip">{t('roster.count', { count: roster.players.length })}</span>
        </h2>
      </div>
      {players.length === 0 ? (
        <p className="text-muted">{t('roster.empty')}</p>
      ) : (
        <ul className="member-list">
          {players.map((p) => (
            <MemberRow
              key={p.id}
              mode={mode}
              team={team}
              player={p}
              release={releases.find((l) => l.player.id === p.id && l.status === 'pending')}
              position={positionOf(p)}
              positionError={positionError?.player === p.id ? positionError.code : null}
              onPosition={(position) => move(p, position)}
              onSaved={onSaved}
            />
          ))}
        </ul>
      )}
      <AddPlayer mode={mode} team={team} onSaved={onSaved} />
    </section>
  )
}

interface RowProps {
  mode: Mode
  team: Team
  player: RosterPlayer
  release?: Release // the pending request to drop this player (president mode)
  position: Position | ''
  positionError: ErrorCode | null
  onPosition: (position: Position | '') => void
  onSaved: () => Promise<void>
}

function MemberRow({ mode, team, player: p, release, position, positionError, onPosition, onSaved }: RowProps) {
  const { t } = useTranslation('admin')
  const { t: tc, i18n } = useTranslation()
  const id = useId()
  const [action, run] = useAction()
  const [editing, setEditing] = useState(false)
  const [removing, setRemoving] = useState(false)
  const [unlinking, setUnlinking] = useState(false)
  const unlinkButton = useRef<HTMLButtonElement>(null)
  const nameLink = useRef<HTMLAnchorElement>(null)
  const unlinked = useRef(false) // the confirm was open
  const pending = p.status === 'pending'

  // Once the confirm closes, focus goes back to Unlink, or to the player's
  // name when the user is gone and Unlink with them.
  useEffect(() => {
    if (!unlinking && unlinked.current) (unlinkButton.current ?? nameLink.current)?.focus()
    unlinked.current = unlinking
  }, [unlinking])

  const refreshed = (r: Refreshed) =>
    [
      t(r.linked ? 'roster.refresh.linked' : 'roster.refresh.notLinked'),
      t('roster.refresh.matches', { count: r.matches, n: formatNumber(r.matches, i18n.language) }),
      ...(r.complete ? [] : [t('roster.refresh.partial')]),
    ].join(' · ')

  const write = async (key: string, call: () => Promise<unknown>, done: string) => {
    if (await run(key, call, done)) await onSaved()
  }

  // Refused or not, the roster reloads, while the confirm stays busy:
  // another admin may have unlinked first. It closes on the reloaded row.
  const unlink = async (user: UserRef) => {
    const write = async () => {
      try {
        await admin.unlink(p.id)
      } finally {
        await onSaved()
      }
    }
    await run('unlink', write, t('roster.unlinked', { name: user.name, nickname: p.nickname }))
    setUnlinking(false)
  }

  return (
    <li className="member">
      <div className="member__who">
        {pending ? (
          <span className="member__name">{p.nickname}</span>
        ) : (
          <Link ref={nameLink} className="member__name" to={`${PLAYERS_PATH}/${p.id}-${p.slug}`}>
            {p.nickname}
          </Link>
        )}
        <span className="member__riot">
          {p.riotId ?? t('roster.noRiotId')}
          {p.riotId && !pending && (
            <>
              <Icon name={p.riotLinked ? 'check' : 'hourglass'} />
              {t(p.riotLinked ? 'roster.collected' : 'roster.notCollected')}
            </>
          )}
          {pending && p.proposedBy && <span>· {t('roster.proposedBy', { name: p.proposedBy.name })}</span>}
          {p.user && <span>· {t('roster.linkedTo', { name: p.user.name })}</span>}
        </span>
        {positionError ? (
          <span className="panel-status panel-status--error" id={`${id}position`} role="alert">
            <Icon name="alert" />
            {t(`errors.${positionError}`)}
          </span>
        ) : (
          <ActionStatus action={action} />
        )}
      </div>
      <div className="member__chips">
        {p.president && (
          <span className="chip chip--gold">
            <Icon name="flag" />
            {t('roster.president')}
          </span>
        )}
        {pending && (
          <span className="chip chip--accent">
            <Icon name="hourglass" />
            {t('roster.pending')}
          </span>
        )}
        {p.pendingRiotId && (
          <span className="chip chip--accent">
            <Icon name="hourglass" />
            {t('roster.pendingRiotId', { riotId: p.pendingRiotId })}
          </span>
        )}
      </div>
      {editing ? (
        <EditPlayer
          mode={mode}
          player={p}
          onDone={async (saved) => {
            setEditing(false)
            if (saved) await onSaved()
          }}
        />
      ) : unlinking && p.user ? (
        <UnlinkConfirm
          player={p}
          user={p.user}
          busy={action.busy === 'unlink'}
          onConfirm={unlink}
          onCancel={() => setUnlinking(false)}
        />
      ) : (
        <div className="member__controls">
          <select
            className="input input--sm member__position"
            aria-label={t('roster.positionOf', { nickname: p.nickname })}
            aria-invalid={positionError ? true : undefined}
            aria-describedby={positionError ? `${id}position` : undefined}
            value={position}
            onChange={(event) => onPosition(event.target.value as Position | '')}
          >
            <option value="">{t('roster.positionUnset')}</option>
            {POSITIONS.map((pos) => (
              <option key={pos} value={pos}>
                {tc(`position.${pos}`)}
              </option>
            ))}
          </select>
          <div className="member__actions">
            {mode === 'admin' && !pending && !p.president && (
              <button
                className="btn btn--ghost btn--sm"
                type="button"
                aria-label={t('roster.makePresidentOf', { nickname: p.nickname })}
                aria-busy={action.busy === 'president'}
                disabled={action.busy !== null}
                onClick={() => write('president', () => admin.president(team.id, p.id), t('roster.presidentSaved', { nickname: p.nickname }))}
              >
                {t('roster.makePresident')}
              </button>
            )}
            {pending ? (
              mode === 'admin' ? (
                <>
                  <button
                    className="btn btn--primary btn--sm"
                    type="button"
                    aria-busy={action.busy === 'approve'}
                    disabled={action.busy !== null}
                    onClick={() => write('approve', () => admin.decideProposal(team.id, p.id, 'approve'), t('decided.approved'))}
                  >
                    {t('decide.approve')}
                  </button>
                  <button
                    className="btn btn--danger btn--sm"
                    type="button"
                    aria-busy={action.busy === 'reject'}
                    disabled={action.busy !== null}
                    onClick={() => write('reject', () => admin.decideProposal(team.id, p.id, 'reject'), t('decided.rejected'))}
                  >
                    {t('decide.reject')}
                  </button>
                </>
              ) : (
                <button
                  className="btn btn--ghost btn--sm"
                  type="button"
                  aria-busy={action.busy === 'withdraw'}
                  disabled={action.busy !== null}
                  onClick={() => write('withdraw', () => president.withdraw(p.id), t('roster.withdrawn'))}
                >
                  {t('roster.withdraw')}
                </button>
              )
            ) : (
              <>
                {mode === 'admin' && p.riotId && (
                  <button
                    className="btn btn--ghost btn--sm"
                    type="button"
                    aria-busy={action.busy === 'refresh'}
                    disabled={action.busy !== null}
                    onClick={() => run('refresh', () => admin.refresh(p.id), refreshed)}
                  >
                    {t('roster.refresh.button')}
                  </button>
                )}
                <button className="btn btn--ghost btn--sm" type="button" onClick={() => setEditing(true)}>
                  {t(mode === 'admin' ? 'roster.edit' : p.riotId ? 'roster.fixRiotId' : 'roster.sendRiotId')}
                </button>
                {mode === 'admin' && p.user && (
                  <button
                    ref={unlinkButton}
                    className="btn btn--ghost btn--sm"
                    type="button"
                    aria-label={t('roster.unlinkOf', { name: p.user.name, nickname: p.nickname })}
                    disabled={action.busy !== null}
                    onClick={() => setUnlinking(true)}
                  >
                    {t('roster.unlink')}
                  </button>
                )}
                {mode === 'admin' &&
                  (removing ? (
                    <>
                      <button
                        className="btn btn--danger btn--sm"
                        type="button"
                        aria-busy={action.busy === 'remove'}
                        disabled={action.busy !== null}
                        onClick={() => write('remove', () => admin.removePlayer(team.id, p.id), t('roster.removed', { nickname: p.nickname }))}
                      >
                        {t('roster.removeConfirm', { nickname: p.nickname })}
                      </button>
                      <button className="btn btn--ghost btn--sm" type="button" onClick={() => setRemoving(false)}>
                        {t('cancel')}
                      </button>
                    </>
                  ) : (
                    <button className="btn btn--danger btn--sm" type="button" onClick={() => setRemoving(true)}>
                      {t('roster.remove')}
                    </button>
                  ))}
                {/* A president asks an admin to drop a player (the user, 2026-12-06); never themself. */}
                {mode === 'president' &&
                  p.status === 'approved' &&
                  !p.president &&
                  (release ? (
                    <>
                      <span className="chip chip--accent">
                        <Icon name="hourglass" />
                        {t('releases.pending')}
                      </span>
                      <button
                        className="btn btn--ghost btn--sm"
                        type="button"
                        aria-busy={action.busy === 'release'}
                        disabled={action.busy !== null}
                        onClick={() => write('release', () => president.cancelRelease(release.id), t('releases.cancelled', { nickname: p.nickname }))}
                      >
                        {t('releases.cancel')}
                      </button>
                    </>
                  ) : removing ? (
                    <>
                      <button
                        className="btn btn--danger btn--sm"
                        type="button"
                        aria-busy={action.busy === 'release'}
                        disabled={action.busy !== null}
                        onClick={() => write('release', () => president.release(p.id), t('releases.requested', { nickname: p.nickname }))}
                      >
                        {t('releases.confirm', { nickname: p.nickname })}
                      </button>
                      <button className="btn btn--ghost btn--sm" type="button" onClick={() => setRemoving(false)}>
                        {t('cancel')}
                      </button>
                    </>
                  ) : (
                    <button className="btn btn--danger btn--sm" type="button" onClick={() => setRemoving(true)}>
                      {t('releases.request')}
                    </button>
                  ))}
              </>
            )}
          </div>
        </div>
      )}
      {mode === 'admin' && !pending && <PlayerImageEditor player={p} onSaved={onSaved} />}
      {mode === 'admin' && !pending && <PlayerAdminTools player={p} onSaved={onSaved} />}
    </li>
  )
}

// The admin edits a player's nickname and Riot ID; a president sends a
// Riot ID for an admin to approve.
function EditPlayer({ mode, player, onDone }: { mode: Mode; player: RosterPlayer; onDone: (saved: boolean) => void }) {
  const { t } = useTranslation('admin')
  const id = useId()
  const [nickname, setNickname] = useState(player.nickname)
  const [riotId, setRiotId] = useState(player.pendingRiotId ?? player.riotId ?? '')
  const [action, run] = useAction()

  async function submit(event: FormEvent) {
    event.preventDefault()
    const ok =
      mode === 'admin'
        ? await run('save', () => admin.editPlayer(player.id, nickname, riotId.trim()), t('roster.saved'))
        : await run('save', () => president.riotId(player.id, riotId), t('roster.riotIdSent'))
    if (ok) onDone(true)
  }

  return (
    <form className="panel-form member__edit" onSubmit={submit}>
      {mode === 'admin' && (
        <TextField id={`${id}nickname`} label={t('form.nickname')} value={nickname} onChange={setNickname} required maxLength={24} />
      )}
      <TextField
        id={`${id}riot`}
        label={t('form.riotId')}
        value={riotId}
        onChange={setRiotId}
        hint={t(mode === 'admin' ? 'form.riotIdAdminHint' : 'form.riotIdPresidentHint')}
        required={mode === 'president'}
        autoComplete="off"
        spellCheck={false}
      />
      <div className="panel-actions">
        <button className="btn btn--primary btn--sm" type="submit" aria-busy={action.busy !== null} disabled={action.busy !== null}>
          {t(mode === 'admin' ? 'roster.save' : 'roster.send')}
        </button>
        <button className="btn btn--ghost btn--sm" type="button" onClick={() => onDone(false)}>
          {t('cancel')}
        </button>
        <ActionStatus action={action} />
      </div>
    </form>
  )
}

interface UnlinkProps {
  player: RosterPlayer
  user: UserRef
  busy: boolean
  onConfirm: (user: UserRef) => void
  onCancel: () => void
}

// The admin's confirm step before unlinking a player's Discord user: what
// follows, then the confirm button, which takes the focus
// (docs/league_rules.md, Linking a Discord account to a player).
function UnlinkConfirm({ player, user, busy, onConfirm, onCancel }: UnlinkProps) {
  const { t } = useTranslation('admin')
  const id = useId()
  const confirm = useRef<HTMLButtonElement>(null)
  const names = { name: user.name, nickname: player.nickname }

  useEffect(() => {
    confirm.current?.focus()
  }, [])

  return (
    <div className="panel-form member__edit" role="group" aria-label={t('roster.unlinkOf', names)}>
      <p id={`${id}what`}>
        {t('roster.unlinkWhat', names)}
        {player.president && <> {t('roster.unlinkPresident', names)}</>}
      </p>
      <div className="panel-actions">
        <button
          ref={confirm}
          className="btn btn--danger btn--sm"
          type="button"
          aria-describedby={`${id}what`}
          aria-busy={busy}
          disabled={busy}
          onClick={() => onConfirm(user)}
        >
          {t('roster.unlinkConfirm', { name: user.name })}
        </button>
        <button className="btn btn--ghost btn--sm" type="button" onClick={onCancel}>
          {t('cancel')}
        </button>
      </div>
    </div>
  )
}

// Adds a player to the team (the admin) or proposes one (a president),
// behind a button so a long page of rosters stays short.
function AddPlayer({ mode, team, onSaved }: { mode: Mode; team: Team; onSaved: () => Promise<void> }) {
  const { t } = useTranslation('admin')
  const { t: tc } = useTranslation()
  const id = useId()
  const empty: NewPlayer = { nickname: '', riotId: '', position: '' }
  const [open, setOpen] = useState(false)
  const [player, setPlayer] = useState<NewPlayer>(empty)
  const [action, run] = useAction()

  async function submit(event: FormEvent) {
    event.preventDefault()
    const added =
      mode === 'admin'
        ? await run('add', () => admin.addPlayer(team.id, player), (p) => t('add.added', { nickname: p.nickname }))
        : await run('add', () => president.propose(player), (p) => t('add.proposed', { nickname: p.nickname }))
    if (added) {
      setPlayer(empty)
      await onSaved()
    }
  }

  if (!open)
    return (
      <div className="panel-actions">
        <button className="btn btn--ghost btn--sm" type="button" onClick={() => setOpen(true)}>
          {t(mode === 'admin' ? 'add.open' : 'add.openPropose')}
        </button>
        <ActionStatus action={action} />
      </div>
    )

  return (
    <form className="panel-form" aria-label={t(mode === 'admin' ? 'add.title' : 'add.titlePropose', { team: team.name })} onSubmit={submit}>
      <TextField
        id={`${id}nickname`}
        label={t('form.nickname')}
        value={player.nickname}
        onChange={(nickname) => setPlayer({ ...player, nickname })}
        hint={t('form.nicknameHint')}
        required
        maxLength={24}
      />
      <TextField
        id={`${id}riot`}
        label={t('form.riotId')}
        value={player.riotId}
        onChange={(riotId) => setPlayer({ ...player, riotId })}
        placeholder={t('freeAgent.riotId.placeholder', { ns: 'join' })}
        hint={mode === 'admin' ? t('form.riotIdOptional') : undefined}
        required={mode !== 'admin'}
        autoComplete="off"
        spellCheck={false}
      />
      <label className="field">
        <span className="field__label">{t('form.position')}</span>
        <select
          className="input"
          value={player.position}
          onChange={(event) => setPlayer({ ...player, position: event.target.value as Position | '' })}
        >
          <option value="">{t('roster.positionUnset')}</option>
          {POSITIONS.map((pos) => (
            <option key={pos} value={pos}>
              {tc(`position.${pos}`)}
            </option>
          ))}
        </select>
      </label>
      <div className="panel-actions">
        <button className="btn btn--primary btn--sm" type="submit" aria-busy={action.busy !== null} disabled={action.busy !== null}>
          {t(mode === 'admin' ? 'add.submit' : 'add.submitPropose')}
        </button>
        <button className="btn btn--ghost btn--sm" type="button" onClick={() => setOpen(false)}>
          {t('cancel')}
        </button>
      </div>
      <ActionStatus action={action} />
    </form>
  )
}
