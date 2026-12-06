import { type FormEvent, useEffect, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Season } from '../api'
import { hideOnError } from '../art'
import { Icon } from '../components/Icon'
import { formatDateTime, formatNumber } from '../format'
import { championIcon, formatValue } from '../players/card'
import {
  admin,
  codeOf,
  type ErrorCode,
  type Loadable,
  type Missing,
  type Side,
  type TestEntry,
  type TestGame,
  type TestLine,
  type Tournament,
} from './api'
import { useAction } from './action'
import { ActionStatus, LoadError } from './Panel'
import { CodeValue, MissingNotice, ModeBanner } from './TournamentCodes'

// Test games (design-manual → Panels, Test game; Box score; docs/riot_data.md,
// Test games): a game outside the season to try the Riot pipeline — two
// sides of league players or Riot IDs, a code, a pasted match and its box
// score as the championship will show one. Never counts anywhere.

const SIDES: Side[] = ['blue', 'red']
const MAX_SIDE = 5
const MAX_NAME = 60

// Riot ID: a name of 3–16 characters, a tag of 3–5 (letters, digits, spaces).
const RIOT_ID = /^[\p{L}\p{N} ]{3,16}#[\p{L}\p{N}]{3,5}$/u

// Someone on a side of the form: a season player, or a Riot ID typed.
type Person = { playerId: number; nickname: string } | { riotId: string }
const key = (p: Person) => ('playerId' in p ? `p${p.playerId}` : `r${p.riotId.toLocaleLowerCase()}`)
const label = (p: Person) => ('playerId' in p ? p.nickname : p.riotId)
const toEntry = (p: Person): TestEntry => ('playerId' in p ? { playerId: p.playerId } : { riotId: p.riotId })

// Riot's queue ids with words of their own (docs/riot_data.md); any other
// is named by its number.
const QUEUES: Record<number, 'custom' | 'draft' | 'solo' | 'blind' | 'flex' | 'quickplay' | undefined> = {
  0: 'custom',
  400: 'draft',
  420: 'solo',
  430: 'blind',
  440: 'flex',
  490: 'quickplay',
}

// Why a side's field refused what was typed.
type AddProblem = 'unknown' | 'full' | 'twice'
const COOP = [830, 840, 850, 870, 880, 890]

interface Props {
  season: Season
  tournament: Loadable<Tournament>
  reloadTournament: () => Promise<void>
}

export function TestGames({ season, tournament, reloadTournament }: Props) {
  const { t } = useTranslation('admin')
  const id = useId()
  const mode = tournament.status === 'ready' ? tournament.value.mode : 'off'
  const [list, setList] = useState<TestGame[] | null>(null) // the games as shown, with the writes made here
  const [loadError, setLoadError] = useState<ErrorCode | null>(null)
  const [attempt, setAttempt] = useState(0) // a retry after a failed load
  const [open, setOpen] = useState<number | null>(null)
  const [creating, setCreating] = useState(false)
  const [name, setName] = useState('')
  const [sides, setSides] = useState<[Person[], Person[]]>([[], []])
  const [typed, setTyped] = useState<[string, string]>(['', ''])
  const [problem, setProblem] = useState<{ side: number; code: AddProblem } | null>(null)
  const [nameBad, setNameBad] = useState(false)
  const [createAction, runCreate] = useAction()

  // Loads the list once, and again on a retry; the writes made here keep
  // it current without another load.
  useEffect(() => {
    let live = true
    admin
      .testGames()
      .then((games) => live && setList(games))
      .catch((err: unknown) => live && setLoadError(codeOf(err)))
    return () => {
      live = false
    }
  }, [attempt])

  function retry() {
    setLoadError(null)
    setAttempt((a) => a + 1)
  }

  const players = season.teams.flatMap((team) => team.roster.map((r) => ({ playerId: r.playerId, nickname: r.nickname })))

  // Adds whoever the side's field names: a season player by nickname, or a
  // Riot ID; refused with the reason under the field.
  function add(side: number) {
    const text = typed[side].trim()
    const player = players.find((p) => p.nickname.toLocaleLowerCase() === text.toLocaleLowerCase())
    const person: Person | null = player ?? (RIOT_ID.test(text) ? { riotId: text } : null)
    if (!person) return setProblem({ side, code: 'unknown' })
    if (sides[side].length >= MAX_SIDE) return setProblem({ side, code: 'full' })
    if (sides.some((s) => s.some((p) => key(p) === key(person)))) return setProblem({ side, code: 'twice' })
    setSides((s) => (s.map((list, i) => (i === side ? [...list, person] : list)) as [Person[], Person[]]))
    setTyped((v) => (v.map((x, i) => (i === side ? '' : x)) as [string, string]))
    setProblem(null)
  }

  function remove(side: number, who: Person) {
    setSides((s) => (s.map((list, i) => (i === side ? list.filter((p) => key(p) !== key(who)) : list)) as [Person[], Person[]]))
  }

  function reset() {
    setCreating(false)
    setName('')
    setSides([[], []])
    setTyped(['', ''])
    setProblem(null)
    setNameBad(false)
  }

  async function create(e: FormEvent) {
    e.preventDefault()
    const trimmed = name.trim()
    if (trimmed === '' || trimmed.length > MAX_NAME) return setNameBad(true)
    setNameBad(false)
    let made: TestGame | undefined
    const ok = await runCreate(
      'create',
      async () => (made = await admin.createTestGame({ name: trimmed, sides: [sides[0].map(toEntry), sides[1].map(toEntry)] })),
      t('test.created'),
    )
    if (ok && made) {
      setList((l) => [made as TestGame, ...(l ?? [])])
      setOpen(made.id)
      reset()
    }
  }

  const sideField = (side: number) => {
    const sideName = t(`test.side.${SIDES[side]}`)
    return (
      <fieldset key={side} className="test-side">
        <legend>{sideName}</legend>
        {sides[side].length > 0 && (
          <ul className="test-side__people">
            {sides[side].map((p) => (
              <li key={key(p)}>
                {label(p)}
                <button
                  className="btn btn--ghost btn--sm"
                  type="button"
                  aria-label={t('test.removeFrom', { who: label(p), side: sideName })}
                  onClick={() => remove(side, p)}
                >
                  {t('test.remove')}
                </button>
              </li>
            ))}
          </ul>
        )}
        <div className="field">
          <label className="field__label" htmlFor={`${id}side${side}`}>
            {t('test.add.label', { side: sideName })}
          </label>
          <div className="test-side__add">
            <input
              id={`${id}side${side}`}
              className="input input--sm"
              list={`${id}players`}
              value={typed[side]}
              autoComplete="off"
              placeholder={t('test.add.placeholder')}
              aria-invalid={problem?.side === side || undefined}
              aria-describedby={`${id}side${side}hint`}
              onChange={(e) => setTyped((v) => (v.map((x, i) => (i === side ? e.target.value : x)) as [string, string]))}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault()
                  add(side)
                }
              }}
            />
            <button className="btn btn--ghost btn--sm" type="button" disabled={typed[side].trim() === ''} onClick={() => add(side)}>
              {t('test.add.button')}
            </button>
          </div>
          <span className={problem?.side === side ? 'field__error' : 'field__hint'} id={`${id}side${side}hint`}>
            {problem?.side === side ? t(`test.add.${problem.code}`) : t('test.add.hint', { max: MAX_SIDE })}
          </span>
        </div>
      </fieldset>
    )
  }

  return (
    <div className="panel-stack">
      <ModeBanner tournament={tournament} retry={reloadTournament} />
      <p className="text-muted">{t('test.note')}</p>
      <div className="panel-actions">
        <button
          className="btn btn--primary btn--sm"
          type="button"
          aria-expanded={creating}
          aria-controls={`${id}new`}
          onClick={() => (creating ? reset() : setCreating(true))}
        >
          {t('test.new')}
        </button>
      </div>
      {creating && (
        <form className="panel-form test-game__form" id={`${id}new`} onSubmit={create} noValidate aria-label={t('test.new')}>
          <div className="field">
            <label className="field__label" htmlFor={`${id}name`}>
              {t('test.name')}
            </label>
            <input
              id={`${id}name`}
              className="input"
              value={name}
              maxLength={MAX_NAME}
              autoComplete="off"
              aria-invalid={nameBad || undefined}
              aria-describedby={`${id}nameHint`}
              onChange={(e) => setName(e.target.value)}
            />
            <span className={nameBad ? 'field__error' : 'field__hint'} id={`${id}nameHint`}>
              {t('test.nameHint', { max: MAX_NAME })}
            </span>
          </div>
          {SIDES.map((_, side) => sideField(side))}
          <datalist id={`${id}players`}>
            {players.map((p) => (
              <option key={p.playerId} value={p.nickname} />
            ))}
          </datalist>
          <div className="panel-actions">
            <button className="btn btn--primary btn--sm" type="submit" disabled={createAction.busy !== null} aria-busy={createAction.busy === 'create'}>
              {t('test.create')}
            </button>
            <button className="btn btn--ghost btn--sm" type="button" onClick={reset}>
              {t('cancel')}
            </button>
            <ActionStatus action={createAction} />
          </div>
        </form>
      )}
      {loadError && list === null ? (
        <LoadError code={loadError} retry={retry} />
      ) : list === null ? (
        <p className="status-screen" role="status">
          {t('gate.loading')}
        </p>
      ) : list.length === 0 ? (
        <p className="text-muted">{t('test.empty')}</p>
      ) : (
        list.map((g) => (
          <TestGameCard
            key={g.id}
            game={g}
            mode={mode}
            timeZone={season.timezone}
            open={open === g.id}
            onToggle={() => setOpen(open === g.id ? null : g.id)}
            onChanged={(next) => setList((l) => (l ?? []).map((x) => (x.id === next.id ? next : x)))}
            onDeleted={() => setList((l) => (l ?? []).filter((x) => x.id !== g.id))}
            reloadTournament={reloadTournament}
          />
        ))
      )}
    </div>
  )
}

interface CardProps {
  game: TestGame // as listed: no lines
  mode: Tournament['mode']
  timeZone: string
  open: boolean
  onToggle: () => void
  onChanged: (game: TestGame) => void
  onDeleted: () => void
  reloadTournament: () => Promise<void>
}

// One test game in the series editor's card: its name, who made it, its
// chip and the Open toggle; open, the sides, the code, the match and the
// box score.
function TestGameCard({ game, mode, timeZone, open, onToggle, onChanged, onDeleted, reloadTournament }: CardProps) {
  const { t, i18n } = useTranslation('admin')
  const id = useId()
  const lng = i18n.language
  const [detail, setDetail] = useState<TestGame | null>(null)
  const [loadError, setLoadError] = useState<ErrorCode | null>(null)
  const [attempt, setAttempt] = useState(0)
  const [matchId, setMatchId] = useState('')
  const [missing, setMissing] = useState<Missing[]>([])
  const [confirming, setConfirming] = useState(false)
  const [codeAction, runCode] = useAction()
  const [matchAction, runMatch] = useAction()
  const [deleteAction, runDelete] = useAction()

  // Open, the game's detail: its lines and, while the code waits, the
  // lobby's events (one Riot request each, so only on open and Refresh).
  useEffect(() => {
    if (!open) return
    let live = true
    admin
      .testGame(game.id)
      .then((g) => {
        if (!live) return
        setLoadError(null)
        setDetail(g)
        setMatchId((m) => m || (g.match?.matchId ?? ''))
      })
      .catch((err: unknown) => live && setLoadError(codeOf(err)))
    return () => {
      live = false
    }
  }, [open, game.id, attempt])

  function refresh() {
    setLoadError(null)
    setAttempt((a) => a + 1)
  }

  function landed(g: TestGame) {
    setDetail(g)
    onChanged({ ...g, lines: null, lobbyEvents: null })
  }

  async function generate() {
    let got: Missing[] = []
    const ok = await runCode('code', async () => (got = (await admin.testCode(game.id)).missing), t('test.codeMade'))
    setMissing(ok ? got : [])
    if (ok) {
      refresh()
      await reloadTournament()
    }
  }

  async function read(e: FormEvent) {
    e.preventDefault()
    let got: TestGame | undefined
    const ok = await runMatch('match', async () => (got = await admin.testMatch(game.id, matchId.trim())), t('test.matchRead'))
    if (ok && got) landed(got)
  }

  async function remove() {
    if (await runDelete('delete', () => admin.deleteTestGame(game.id), t('test.deleted'))) onDeleted()
  }

  const shown = detail ?? game
  const code = shown.code
  const waiting = code !== null && code.games.length === 0 && shown.match === null
  const person = (p: { nickname: string | null; riotId: string | null }) => p.nickname ?? p.riotId ?? '?'

  return (
    <article className="series-edit" aria-label={game.name}>
      <div className="series-edit__head">
        <span className="test-game__title">
          <strong>{game.name}</strong>
          <span className="text-muted">{t('test.by', { name: game.createdBy.name, date: formatDateTime(game.createdAt, lng, timeZone) })}</span>
        </span>
        {shown.match ? (
          <span className="chip chip--success">
            <Icon name="check" />
            {t('test.chip.read')}
          </span>
        ) : (
          waiting && (
            <span className="chip chip--accent">
              <Icon name="hourglass" />
              {t('test.chip.waiting')}
            </span>
          )
        )}
        <button
          className="btn btn--ghost btn--sm series-edit__toggle"
          type="button"
          aria-expanded={open}
          aria-controls={`${id}body`}
          onClick={onToggle}
        >
          {t(open ? 'series.close' : 'series.open')}
        </button>
      </div>
      {open && (
        <div className="series-edit__body" id={`${id}body`}>
          {loadError ? (
            <div className="test-game__wide">
              <LoadError code={loadError} retry={refresh} />
            </div>
          ) : detail === null ? (
            <p className="text-muted" role="status">
              {t('gate.loading')}
            </p>
          ) : (
            <>
              <div className="series-edit__part test-game__wide" role="group" aria-label={t('test.sides')}>
                <span className="series-edit__label">{t('test.sides')}</span>
                <div className="test-game__sides">
                  {SIDES.map((side, i) => (
                    <ul key={side} className="test-game__side" aria-label={t(`test.side.${side}`)}>
                      <li className="series-edit__label">{t(`test.side.${side}`)}</li>
                      {detail.sides[i].length === 0 ? (
                        <li className="text-muted">{t('test.anyone')}</li>
                      ) : (
                        detail.sides[i].map((p) => (
                          <li key={person(p)} className="test-game__person">
                            {person(p)}
                            <span>
                              <Icon name={p.linked ? 'check' : 'hourglass'} />
                              {t(p.linked ? 'roster.collected' : 'roster.notCollected')}
                            </span>
                          </li>
                        ))
                      )}
                    </ul>
                  ))}
                </div>
              </div>
              {(mode !== 'off' || code) && (
                <div className="series-edit__part">
                  <span className="series-edit__label">{t('test.code')}</span>
                  {code && <CodeValue code={code.code} what={game.name} />}
                  {mode !== 'off' && (
                    <div className="panel-actions">
                      <button
                        className="btn btn--ghost btn--sm"
                        type="button"
                        disabled={codeAction.busy !== null}
                        aria-busy={codeAction.busy === 'code'}
                        onClick={generate}
                      >
                        {t(code ? 'codes.another' : 'codes.generate')}
                      </button>
                      <ActionStatus action={codeAction} />
                    </div>
                  )}
                  <MissingNotice missing={missing} />
                  {code && code.games.length === 0 && (
                    <>
                      <span className="series-edit__label">{t('test.lobby')}</span>
                      {detail.lobbyEvents === null ? (
                        <p className="text-muted">{t('test.lobbyUnavailable')}</p>
                      ) : detail.lobbyEvents.length === 0 ? (
                        <p className="text-muted">{t('test.lobbyEmpty')}</p>
                      ) : (
                        <ol className="test-game__events" aria-label={t('test.lobby')}>
                          {detail.lobbyEvents.map((e, i) => (
                            <li key={i}>
                              <time dateTime={e.at ?? undefined}>{e.at ? formatDateTime(e.at, lng, timeZone) : t('audit.noTime')}</time>
                              <span>{e.nickname || e.riotId ? `${e.type} · ${e.nickname ?? e.riotId}` : e.type}</span>
                            </li>
                          ))}
                        </ol>
                      )}
                      <div className="panel-actions">
                        <button className="btn btn--ghost btn--sm" type="button" onClick={refresh}>
                          {t('test.refresh')}
                        </button>
                      </div>
                    </>
                  )}
                </div>
              )}
              <form className="series-edit__part" onSubmit={read}>
                <span className="series-edit__label">{t('test.match')}</span>
                <div className="field">
                  <label className="field__label" htmlFor={`${id}match`}>
                    {t('test.matchId')}
                  </label>
                  <input
                    id={`${id}match`}
                    className="input"
                    value={matchId}
                    placeholder="BR1_3310192592"
                    autoComplete="off"
                    aria-describedby={`${id}matchHint`}
                    onChange={(e) => setMatchId(e.target.value)}
                  />
                  <span className="field__hint" id={`${id}matchHint`}>
                    {t('test.matchIdHint')}
                  </span>
                </div>
                <div className="panel-actions">
                  <button
                    className="btn btn--primary btn--sm"
                    type="submit"
                    disabled={matchId.trim() === '' || matchAction.busy !== null}
                    aria-busy={matchAction.busy === 'match'}
                  >
                    {t('test.read')}
                  </button>
                  <ActionStatus action={matchAction} />
                </div>
              </form>
              {detail.match && detail.lines && <BoxScore match={detail.match} lines={detail.lines} timeZone={timeZone} />}
              <div className="panel-actions test-game__wide">
                {confirming ? (
                  <>
                    <button
                      className="btn btn--danger btn--sm"
                      type="button"
                      autoFocus
                      disabled={deleteAction.busy !== null}
                      aria-busy={deleteAction.busy === 'delete'}
                      onClick={remove}
                    >
                      {t('test.deleteConfirm', { name: game.name })}
                    </button>
                    <button className="btn btn--ghost btn--sm" type="button" onClick={() => setConfirming(false)}>
                      {t('cancel')}
                    </button>
                  </>
                ) : (
                  <button className="btn btn--danger btn--sm" type="button" onClick={() => setConfirming(true)}>
                    {t('test.delete')}
                  </button>
                )}
                <ActionStatus action={deleteAction} />
              </div>
            </>
          )}
        </div>
      )}
    </article>
  )
}

interface BoxProps {
  match: NonNullable<TestGame['match']>
  lines: TestLine[]
  timeZone: string
}

// The match's lines by side as the championship box score will show them
// (design-manual → Box score): league players and named Riot IDs only.
function BoxScore({ match, lines, timeZone }: BoxProps) {
  const { t, i18n } = useTranslation('admin')
  const { t: tp } = useTranslation('players')
  const { t: tc } = useTranslation()
  const lng = i18n.language
  const num = (v: number | null, options?: Intl.NumberFormatOptions) => (v === null ? '—' : formatNumber(v, lng, options))
  const pct = (v: number | null) => (v === null ? '—' : formatValue(v, 'percent', lng))
  const compact = { notation: 'compact', maximumFractionDigits: 1 } as const
  const known = QUEUES[match.queueId]
  const queue = known
    ? t(`test.queue.${known}`)
    : COOP.includes(match.queueId)
      ? t('test.queue.coop')
      : t('test.queue.other', { id: match.queueId })
  const minutes = Math.floor(match.duration / 60)
  const duration = `${minutes}:${String(match.duration % 60).padStart(2, '0')}`

  return (
    <div className="box-score">
      <span className="series-edit__label">{t('test.boxScore')}</span>
      <p className="box-score__meta">
        {match.matchId} · {queue} · {duration} · {formatDateTime(match.playedAt, lng, timeZone)}
      </p>
      <div className="table-scroll" role="region" aria-label={t('test.boxScoreOf', { match: match.matchId })} tabIndex={0}>
        <table className="table">
          <caption className="sr-only">{t('test.boxScoreOf', { match: match.matchId })}</caption>
          <thead>
            <tr>
              <th scope="col">{t('games.player')}</th>
              <th scope="col">
                <abbr title={tp('games.kdaLong')}>{tp('games.kda')}</abbr>
              </th>
              <th scope="col">{tp('games.cs')}</th>
              <th scope="col">{tp('games.gold')}</th>
              <th scope="col">{tp('games.damage')}</th>
              <th scope="col">{tp('games.vision')}</th>
              <th scope="col">
                <abbr title={tp('games.kpLong')}>{tp('games.kp')}</abbr>
              </th>
              <th scope="col">
                <abbr title={tp('games.shareLong')}>{tp('games.share')}</abbr>
              </th>
            </tr>
          </thead>
          {SIDES.map((side) => {
            const won = match.winner === side
            const rows = lines.filter((l) => l.side === side)
            return (
              <tbody key={side}>
                <tr className="box-score__side">
                  <th scope="rowgroup" colSpan={8}>
                    <span>
                      {t(`test.side.${side}`)}
                      <span className={won ? 'chip chip--success' : 'chip'}>
                        <Icon name={won ? 'check' : 'cross'} />
                        {tp(won ? 'games.win' : 'games.loss')}
                      </span>
                    </span>
                  </th>
                </tr>
                {rows.length === 0 ? (
                  <tr>
                    <td className="box-score__none" colSpan={8}>
                      {t('test.noneOnSide')}
                    </td>
                  </tr>
                ) : (
                  rows.map((l) => (
                    <tr key={`${side}-${l.playerId ?? l.riotId ?? l.champion.id}`}>
                      <th scope="row">
                        <span className="box-score__who">
                          <span className="champ-row__icon" aria-hidden="true">
                            <span>{l.champion.name.slice(0, 2)}</span>
                            <img src={championIcon(l.champion.id)} alt="" loading="lazy" onError={hideOnError} />
                          </span>
                          <span className="box-score__names">
                            <span>{l.champion.name}</span>
                            <span className="box-score__player">
                              {l.nickname ?? l.riotId ?? '?'}
                              {l.position && ` · ${tc(`position.${l.position}`)}`}
                            </span>
                          </span>
                        </span>
                      </th>
                      <td>{tp('games.kdaValue', { kills: l.kills, deaths: l.deaths, assists: l.assists })}</td>
                      <td>{num(l.cs)}</td>
                      <td>{num(l.gold, compact)}</td>
                      <td>{num(l.damage, compact)}</td>
                      <td>{num(l.visionScore)}</td>
                      <td>{pct(l.killParticipation)}</td>
                      <td>{pct(l.damageShare)}</td>
                    </tr>
                  ))
                )}
              </tbody>
            )
          })}
        </table>
      </div>
      <p className="box-score__note">{t('test.othersNote')}</p>
    </div>
  )
}
