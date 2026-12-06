import { type FormEvent, useEffect, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Position, Series, Team } from '../api'
import { Icon } from '../components/Icon'
import { TeamTag } from '../components/TeamTag'
import { formatNumber } from '../format'
import { admin, type ChampionKey, codeOf, type ErrorCode, type GameStats, type ScoreboardInput, type SeriesGame } from './api'
import { type Action, type Run, useAction } from './action'
import { GameFile } from './GameFile'
import { ActionStatus, LoadError } from './Panel'

// A played series' championship games for the player cards, typed from the
// post-game screen or attached from a Riot match (design-manual → Panels,
// Games editor; docs/league_rules.md, Championship games). A game never
// changes the series result.

const LANES: Position[] = ['top', 'jungle', 'mid', 'bot', 'support']
const STATS = ['kills', 'deaths', 'assists', 'cs', 'gold', 'damage', 'visionScore'] as const satisfies readonly (keyof GameStats)[]
type Stat = (typeof STATS)[number]

// A game lasts 10 to 90 minutes (internal/league/games.go).
const MIN_DURATION = 10 * 60
const MAX_DURATION = 90 * 60

interface LineDraft {
  playerId: string // '' until chosen
  champion: string // a champion's name
  stats: Record<Stat, string>
}

interface Draft {
  blue: number
  winner: number | null
  duration: string // mm:ss
  lines: Record<number, LineDraft[]> // by team, by lane
}

// The champions list, fetched once per page.
let championsLoad: Promise<ChampionKey[]> | null = null
const loadChampions = () => (championsLoad ??= admin.champions().catch((err: unknown) => {
  championsLoad = null
  throw err
}))

const emptyStats = (): Record<Stat, string> =>
  Object.fromEntries(STATS.map((s) => [s, ''])) as Record<Stat, string>

// A new game: each lane's player from the roster, blue side team A.
function newDraft(teamA: Team, teamB: Team): Draft {
  const lines = (team: Team) =>
    LANES.map((lane) => ({
      playerId: String(team.roster.find((r) => r.position === lane)?.playerId ?? ''),
      champion: '',
      stats: emptyStats(),
    }))
  return { blue: teamA.id, winner: null, duration: '', lines: { [teamA.id]: lines(teamA), [teamB.id]: lines(teamB) } }
}

const mmss = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`

// A stored game as the form edits it.
function draftOf(g: SeriesGame, teamA: Team, teamB: Team): Draft {
  const draft = newDraft(teamA, teamB)
  for (const p of g.players) {
    const i = LANES.indexOf(p.position)
    const lines = draft.lines[p.teamId]
    if (i < 0 || !lines) continue
    lines[i] = {
      playerId: String(p.playerId),
      champion: p.champion.name,
      stats: Object.fromEntries(STATS.map((s) => [s, String(p[s])])) as Record<Stat, string>,
    }
  }
  return { ...draft, blue: g.blueTeamId, winner: g.winnerTeamId, duration: mmss(g.duration) }
}

// mm:ss (or whole minutes) in seconds; null when it is not a duration.
function parseDuration(text: string): number | null {
  const [m, s = '0', ...rest] = text.trim().split(':')
  const minutes = Number(m)
  const seconds = Number(s)
  if (rest.length > 0 || m === '' || !Number.isInteger(minutes) || !Number.isInteger(seconds) || seconds < 0 || seconds > 59)
    return null
  const total = minutes * 60 + seconds
  return total >= MIN_DURATION && total <= MAX_DURATION ? total : null
}

const count = (text: string): number | null => {
  const n = Number(text)
  return text.trim() !== '' && Number.isInteger(n) && n >= 0 ? n : null
}

interface Problems {
  duration: boolean
  winner: boolean
  lines: Record<number, { player: boolean; champion: boolean; stats: Set<Stat> }[]>
}

// The scoreboard the API takes, or what is missing.
function toInput(draft: Draft, teams: Team[], champions: ChampionKey[]): ScoreboardInput | Problems {
  const byName = new Map(champions.map((c) => [c.name.toLocaleLowerCase(), c.key]))
  const duration = parseDuration(draft.duration)
  const problems: Problems = { duration: duration === null, winner: draft.winner === null, lines: {} }
  let ok = !problems.duration && !problems.winner
  const players: ScoreboardInput['players'] = []
  for (const team of teams) {
    problems.lines[team.id] = draft.lines[team.id].map((line, i) => {
      const champion = byName.get(line.champion.trim().toLocaleLowerCase())
      const stats = STATS.map((s) => [s, count(line.stats[s])] as const)
      const bad = {
        player: line.playerId === '',
        champion: champion === undefined,
        stats: new Set(stats.filter(([, n]) => n === null).map(([s]) => s)),
      }
      if (bad.player || bad.champion || bad.stats.size > 0) ok = false
      else
        players.push({
          playerId: Number(line.playerId),
          teamId: team.id,
          position: LANES[i],
          championId: champion as number,
          ...(Object.fromEntries(stats) as Record<Stat, number>),
        })
      return bad
    })
  }
  if (!ok || duration === null || draft.winner === null) return problems
  return { blueTeamId: draft.blue, winnerTeamId: draft.winner, duration, playedAt: null, players }
}

interface Props {
  series: Series
  teamA: Team
  teamB: Team
  timeZone: string
}

export function GamesEditor({ series, teamA, teamB, timeZone }: Props) {
  const { t, i18n } = useTranslation('admin')
  const { t: tc } = useTranslation()
  const id = useId()
  const played = (series.scoreA ?? 0) + (series.scoreB ?? 0)
  const numbers = Array.from({ length: played }, (_, i) => i + 1)

  const [games, setGames] = useState<SeriesGame[] | null>(null)
  const [loadError, setLoadError] = useState<ErrorCode | null>(null)
  const [attempt, setAttempt] = useState(0) // a retry after a failed load
  const [champions, setChampions] = useState<ChampionKey[]>([])
  const [number, setNumber] = useState(1)
  const [draft, setDraft] = useState<Draft>(() => newDraft(teamA, teamB))
  const [problems, setProblems] = useState<Problems | null>(null)
  const [confirming, setConfirming] = useState<number | null>(null) // the game whose removal awaits a yes
  const [matchId, setMatchId] = useState('')
  const [action, run] = useAction()
  const [attachAction, runAttach] = useAction()
  const [ignoredAction, runIgnored] = useAction()

  // Loads the games and opens the first one not stored yet. A new result
  // or rosters (the season reloaded) start over. Nothing shows until both
  // the games and the champions are in: a failed load is said, with a retry.
  useEffect(() => {
    let live = true
    void Promise.all([admin.games(series.id), loadChampions()])
      .then(([stored, list]) => {
        if (!live) return
        setGames(stored)
        setChampions(list)
        let first = 1
        while (first < played && stored.some((g) => g.number === first)) first++
        const g = stored.find((x) => x.number === first)
        setNumber(first)
        setDraft(g ? draftOf(g, teamA, teamB) : newDraft(teamA, teamB))
        setMatchId(g?.matchId ?? '')
      })
      .catch((err: unknown) => live && setLoadError(codeOf(err)))
    return () => {
      live = false
    }
  }, [series.id, played, teamA, teamB, attempt])

  function retry() {
    setLoadError(null)
    setAttempt((a) => a + 1)
  }

  function pick(n: number, list = games ?? []) {
    const g = list.find((x) => x.number === n)
    setNumber(n)
    setDraft(g ? draftOf(g, teamA, teamB) : newDraft(teamA, teamB))
    setProblems(null)
    setConfirming(null)
    setMatchId(g?.matchId ?? '')
  }

  const stored = games?.find((g) => g.number === number)
  // Games stored beyond the played count, left by a correction to fewer
  // games: the cards ignore them until they are removed.
  const ignored = games?.filter((g) => g.number > played) ?? []
  const teams = draft.blue === teamB.id ? [teamB, teamA] : [teamA, teamB]
  const n = (x: number) => formatNumber(x, i18n.language)

  // Puts a written game in the list, replacing the one of its number.
  function landed(g: SeriesGame) {
    const list = [...(games ?? []).filter((x) => x.number !== g.number), g].sort((a, b) => a.number - b.number)
    setGames(list)
    pick(g.number, list)
  }

  function setLine(team: number, lane: number, change: Partial<LineDraft>) {
    setDraft((d) => ({
      ...d,
      lines: { ...d.lines, [team]: d.lines[team].map((l, i) => (i === lane ? { ...l, ...change } : l)) },
    }))
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    const input = toInput(draft, [teamA, teamB], champions)
    if (!('players' in input)) {
      setProblems(input)
      return
    }
    setProblems(null)
    let saved: SeriesGame | undefined
    const ok = await run(
      'save',
      async () => (saved = await admin.saveGame(series.id, number, input)),
      t('games.saved', { n: n(number) }),
    )
    if (ok && saved) landed(saved)
  }

  async function remove(x: number, runRemove: Run) {
    if (await runRemove('remove', () => admin.deleteGame(series.id, x), t('games.removed', { n: n(x) }))) {
      setGames((list) => (list ?? []).filter((g) => g.number !== x))
      if (x === number) setDraft(newDraft(teamA, teamB))
      setConfirming(null)
    }
  }

  // Remove, confirmed in place.
  const removeButtons = (x: number, busy: Action, runRemove: Run) =>
    confirming === x ? (
      <>
        <button
          className="btn btn--danger btn--sm"
          type="button"
          autoFocus
          disabled={busy.busy !== null}
          aria-busy={busy.busy === 'remove'}
          onClick={() => remove(x, runRemove)}
        >
          {t('games.removeConfirm', { n: n(x) })}
        </button>
        <button className="btn btn--ghost btn--sm" type="button" onClick={() => setConfirming(null)}>
          {t('cancel')}
        </button>
      </>
    ) : (
      <button className="btn btn--danger btn--sm" type="button" onClick={() => setConfirming(x)}>
        {t('games.remove')}
      </button>
    )

  async function attach(e: FormEvent) {
    e.preventDefault()
    let attached: SeriesGame | undefined
    const ok = await runAttach(
      'attach',
      async () => (attached = await admin.attachMatch(series.id, number, matchId.trim())),
      t('games.attached', { n: n(number) }),
    )
    if (ok && attached) landed(attached)
  }

  const sides = (value: number | null, onChange: (team: number) => void, label: 'blueSide' | 'winner') => (
    <div className="field">
      <span className="field__label" id={`${id}${label}`}>
        {t(`games.${label}`)}
      </span>
      <div className="segmented" role="group" aria-labelledby={`${id}${label}`}>
        {[teamA, teamB].map((team) => (
          <button
            key={team.id}
            type="button"
            className="segmented__option"
            aria-pressed={value === team.id}
            onClick={() => onChange(team.id)}
          >
            <TeamTag team={team} />
            <span className="sr-only">{team.name}</span>
          </button>
        ))}
      </div>
      {label === 'winner' && problems?.winner && <span className="field__error">{t('games.invalid.winner')}</span>}
    </div>
  )

  return (
    <div className="series-edit__part games-edit">
      <span className="series-edit__label" id={`${id}games`}>
        {t('games.title')}
      </span>
      <p className="text-muted">{t('games.note')}</p>
      {loadError ? (
        <LoadError code={loadError} retry={retry} />
      ) : games === null ? (
        <p className="text-muted" role="status">
          {t('games.loading')}
        </p>
      ) : (
        <>
          <div className="segmented" role="group" aria-labelledby={`${id}games`}>
            {numbers.map((x) => {
              const done = games.some((g) => g.number === x)
              return (
                <button
                  key={x}
                  type="button"
                  className="segmented__option"
                  aria-pressed={x === number}
                  aria-label={t(done ? 'games.gameStored' : 'games.game', { n: n(x) })}
                  onClick={() => pick(x)}
                >
                  {t('games.game', { n: n(x) })}
                  {done && <Icon name="check" />}
                </button>
              )
            })}
          </div>
          {ignored.map((g) => (
            <div key={g.number} className="notice notice--warning games-edit__ignored" role="group" aria-label={t('games.game', { n: n(g.number) })}>
              <p>{t('games.ignored', { n: n(g.number), count: played })}</p>
              <div className="panel-actions">{removeButtons(g.number, ignoredAction, runIgnored)}</div>
            </div>
          ))}
          {(ignored.length > 0 || ignoredAction.done || ignoredAction.error) && <ActionStatus action={ignoredAction} />}
          {stored && (
            <p className="text-muted">
              {t(stored.source === 'riot' ? 'games.fromRiot' : 'games.typed', { match: stored.matchId ?? '' })}
            </p>
          )}
          <GameFile key={number} seriesId={series.id} number={number} teams={[teamA, teamB]} timeZone={timeZone} onSaved={landed} />
          <form className="panel-form" onSubmit={save} noValidate aria-label={t('games.game', { n: n(number) })}>
            {sides(draft.blue, (blue) => setDraft((d) => ({ ...d, blue })), 'blueSide')}
            {sides(draft.winner, (winner) => setDraft((d) => ({ ...d, winner })), 'winner')}
            <div className="field">
              <label className="field__label" htmlFor={`${id}durationInput`}>
                {t('games.duration')}
              </label>
              <input
                id={`${id}durationInput`}
                className="input"
                placeholder="32:15"
                value={draft.duration}
                aria-invalid={problems?.duration || undefined}
                aria-describedby={`${id}duration`}
                onChange={(e) => setDraft((d) => ({ ...d, duration: e.target.value }))}
              />
              <span className={problems?.duration ? 'field__error' : 'field__hint'} id={`${id}duration`}>
                {t(problems?.duration ? 'games.invalid.duration' : 'games.durationHint')}
              </span>
            </div>
            {teams.map((team) => (
              <fieldset key={team.id} className="games-edit__team">
                <legend>
                  <TeamTag team={team} />
                  {t(team.id === draft.blue ? 'games.blueTeam' : 'games.redTeam', { team: team.name })}
                </legend>
                {LANES.map((lane, i) => {
                  const line = draft.lines[team.id][i]
                  const bad = problems?.lines[team.id]?.[i]
                  return (
                    <div key={lane} className="games-edit__line" role="group" aria-label={`${team.tag} ${tc(`position.${lane}`)}`}>
                      <label className="field">
                        <span className="field__label">{tc(`position.${lane}`)}</span>
                        <select
                          className="input input--sm"
                          value={line.playerId}
                          aria-invalid={bad?.player || undefined}
                          onChange={(e) => setLine(team.id, i, { playerId: e.target.value })}
                        >
                          <option value="">{t('games.player')}</option>
                          {team.roster.map((r) => (
                            <option key={r.playerId} value={r.playerId}>
                              {r.nickname}
                            </option>
                          ))}
                        </select>
                      </label>
                      <label className="field">
                        <span className="field__label">{t('games.champion')}</span>
                        <input
                          className="input input--sm"
                          list={`${id}champions`}
                          value={line.champion}
                          autoComplete="off"
                          aria-invalid={bad?.champion || undefined}
                          onChange={(e) => setLine(team.id, i, { champion: e.target.value })}
                        />
                      </label>
                      <div className="games-edit__stats">
                        {STATS.map((stat) => (
                          <label key={stat} className="field">
                            <span className="field__label">{t(`games.stat.${stat}`)}</span>
                            <input
                              className="input input--sm"
                              inputMode="numeric"
                              value={line.stats[stat]}
                              aria-invalid={bad?.stats.has(stat) || undefined}
                              onChange={(e) => setLine(team.id, i, { stats: { ...line.stats, [stat]: e.target.value } })}
                            />
                          </label>
                        ))}
                      </div>
                    </div>
                  )
                })}
              </fieldset>
            ))}
            {problems && (problems.winner || problems.duration || Object.values(problems.lines).flat().some((l) => l.player || l.champion || l.stats.size > 0)) && (
              <p className="field__error" role="alert">
                {t('games.invalid.form')}
              </p>
            )}
            <div className="panel-actions">
              <button className="btn btn--primary btn--sm" type="submit" disabled={action.busy !== null} aria-busy={action.busy === 'save'}>
                {t('games.save')}
              </button>
              {stored && removeButtons(number, action, run)}
              <ActionStatus action={action} />
            </div>
          </form>
          <form className="panel-form" onSubmit={attach}>
            <div className="field">
              <label className="field__label" htmlFor={`${id}matchInput`}>
                {t('games.matchId')}
              </label>
              <input
                id={`${id}matchInput`}
                className="input"
                value={matchId}
                placeholder="BR1_3310192592"
                autoComplete="off"
                aria-describedby={`${id}match`}
                onChange={(e) => setMatchId(e.target.value)}
              />
              <span className="field__hint" id={`${id}match`}>
                {t('games.matchIdHint')}
              </span>
            </div>
            <div className="panel-actions">
              <button
                className="btn btn--ghost btn--sm"
                type="submit"
                disabled={matchId.trim() === '' || attachAction.busy !== null}
                aria-busy={attachAction.busy === 'attach'}
              >
                {t('games.attach')}
              </button>
              <ActionStatus action={attachAction} />
            </div>
          </form>
          <datalist id={`${id}champions`}>
            {champions.map((c) => (
              <option key={c.key} value={c.name} />
            ))}
          </datalist>
        </>
      )}
    </div>
  )
}
