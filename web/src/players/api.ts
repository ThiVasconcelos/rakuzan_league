import { useCallback, useEffect, useState } from 'react'

// Shapes of the players API (docs/players.md → API) — mirror
// internal/api/players.go and internal/cards (Card v2, Front, Extras,
// Details, game rows).

export type Lane = 'top' | 'jungle' | 'mid' | 'bot' | 'support'
export type CardStatus = 'ok' | 'no_riot_account' | 'not_enough_data'
export type Queue = 'solo' | 'flex'

// Radar axes in their fixed order (docs/league_rules.md, Player cards).
export const AXES = ['fighting', 'damage', 'survival', 'farming', 'gold', 'vision', 'earlyGame', 'precision', 'evasion'] as const
export type Axis = (typeof AXES)[number]

// Each axis's kind (internal/cards Axis.Kind): fixed anchors, or a
// league-referenced low end. Known also where no series has a value, so a
// tip can always say which (a support's farming).
export type AxisKind = 'standard' | 'league'
export const AXIS_KIND: Record<Axis, AxisKind> = {
  fighting: 'league',
  damage: 'standard',
  survival: 'standard',
  farming: 'standard',
  gold: 'standard',
  vision: 'standard',
  earlyGame: 'league',
  precision: 'league',
  evasion: 'league',
}

// The two radar series and the details panel's two views: ranked games, or
// this season's championship games.
export const VIEWS = ['ranked', 'league'] as const
export type View = (typeof VIEWS)[number]

// The Nota Rakuzan: championship games only (docs/riot_data.md, Nota Rakuzan).
export type OverallStatus = 'no_games' | 'few_games' | 'few_peers' | 'provisional' | 'ok'
export interface Overall {
  value: number | null // 55–99; set only while provisional or ok
  status: OverallStatus
  position: Lane | null // the league position: most championship lines this season
  games: number // championship games at that position
  peers: number // players with 3+ games there, self included
}

export type Unit = 'perMin' | 'percent' | 'count' | 'seconds' | 'ratio'

// A radar metric's real value (before shrinkage) and its score.
export interface AxisMetric {
  key: string // killParticipation, csPerMin… (docs/players.md)
  value: number
  unit: Unit
  agg: 'median' | 'mean'
  score: number
}

export interface AxisValue {
  score: number // 1–99
  kind: AxisKind // the UI reads AXIS_KIND
  games: number
  small: boolean // ranked: under 30 games; league: under 6
  metrics: AxisMetric[] // the headline first
}

export type MissingReason = 'not_enough_games' | 'few_skillshots' | 'no_data' | 'not_applicable'

export interface AxisSeries {
  games: number
  position: Lane | null // whose anchors score it
  values: Record<Axis, AxisValue | null>
  missing: Partial<Record<Axis, MissingReason>>
}

export interface TeamRef {
  id: number
  tag: string
  name: string
  color: string
  textColor: string
}

export interface Rank {
  tier: string
  division: string
  lp: number
  wins: number
  losses: number
}

export interface Stats {
  kda: number | null
  csPerMin: number | null
  winRate: number | null // percent
}

export interface Champion {
  id: string // Data Dragon id: Wukong is MonkeyKing
  name: string
}

export interface ChampionStats extends Champion {
  games: number
  winRate: number
  kda: number
}

export interface CardFront {
  status: CardStatus
  position: Lane | null
  queue: Queue | null
  rank: Rank | null
  stats: Stats
  mainChampion: Champion | null
  overall: Overall
}

export interface PlayerSummary extends CardFront {
  id: number
  slug: string
  nickname: string
  riotId: string | null
  team: TeamRef | null // null: a free agent
  president: boolean
  freeAgent: boolean
  substitute: boolean // on the team as a substitute
  linked: boolean // a Discord user has claimed the player
}

// The players list: every team in standings order (one with no approved
// player yet too), then the players, each team's in roster order.
export interface PlayersList {
  teams: TeamRef[]
  players: PlayerSummary[]
}

export type Highlight =
  | { kind: 'axis'; view: View; axis: Axis; value: number }
  | { kind: 'champion'; champion: Champion; games: number; winRate: number }
  | { kind: 'pentakills'; count: number }

// The card keeps the position under player.
export interface Card extends Omit<CardFront, 'position'> {
  player: { id: number; nickname: string; riotId: string | null; position: Lane | null; team: TeamRef | null }
  games: number
  axes: {
    benchmark: string // the benchmarks.json version behind both series
    ranked: AxisSeries | null // null without a Riot account
    league: AxisSeries | null // null with no championship game this season
  }
  topChampions: ChampionStats[]
  highlights: Highlight[]
}

// GET /api/players/{id}/details — the "Mais detalhes" panel.
export interface DetailStat {
  key: string // docs/riot_data.md → Details
  agg: 'median' | 'mean' | 'rate' | 'total' | 'ratio'
  unit: Unit
  value: number
  perGame: number | null // a total's rate per game
  games: number // games where it is known
  reference: number | null // the position's typical value (ranked) or league mean (league)
  axis: Axis | null // the radar axis it feeds
}

export interface DetailGroup {
  key: string // combat, damage, survival, team, farm, vision, objectives, early
  stats: DetailStat[]
}

// [x, y, minute]: x and y 0–1 in image space, origin top-left.
export type MapPoint = [number, number, number]

export interface Timeline {
  games: number
  goldAt: { minute: number; value: number; games: number }[]
  laneDiff: { minute: number; gold: number | null; cs: number | null; xp: number | null; level: number | null; games: number }[]
  earlyTakedowns: number | null // per game, before 10:00
  points: { kills: MapPoint[]; deaths: MapPoint[]; assists: MapPoint[] }
}

// A champion the details panel's filter offers: the position its numbers
// are measured at (where it was played most in the view) and its games there.
export interface ChampionGames extends Champion {
  position: Lane
  games: number
}

export interface Details {
  view: View
  status: 'ok' | 'no_riot_account' | 'no_games'
  queue: Queue | null
  position: Lane | null
  champion: Champion | null // the champion filter; null: every champion
  games: number
  benchmark: string
  groups: DetailGroup[]
  timeline: Timeline | null
  champions: ChampionGames[] // the filter's champions, most played first
  minChampionGames: number // the fewest games at one position a champion needs to be offered: ranked 10
}

// GET /api/players/{id}/games — one row per game, newest first.
export interface GameRow {
  matchId: string | null // null: a typed scoreboard
  source: 'riot' | 'manual'
  queue: Queue | 'league'
  series: { id: number; game: number; opponent: TeamRef } | null
  playedAt: string
  duration: number // seconds
  position: Lane | null
  champion: Champion
  win: boolean
  kills: number
  deaths: number
  assists: number
  cs: number
  gold: number
  damage: number
  visionScore: number
  killParticipation: number | null // percent
  damageShare: number | null // percent
  csAt10: number | null
  timeline: {
    goldDiff10: number | null
    csDiff10: number | null
    xpDiff10: number | null
    goldDiff15: number | null
    csDiff15: number | null
    xpDiff15: number | null
  } | null
}

export interface Profile {
  slug: string
  president: boolean
  freeAgent: boolean
  substitute: boolean
  card: Card
  ranks: { solo: Rank | null; flex: Rank | null }
  champions: ChampionStats[]
  firstGame: string | null
  minGames: number // the fewest games a queue or an axis needs
}

// Case and accents never matter: "joao" finds "João Bigode".
const fold = (s: string) => s.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()

// The players whose nickname or Riot ID holds the query; all for an empty one.
export function matching<P extends Pick<PlayerSummary, 'nickname' | 'riotId'>>(players: P[], query: string): P[] {
  const q = fold(query.trim())
  if (!q) return players
  return players.filter((p) => fold(p.nickname).includes(q) || (p.riotId !== null && fold(p.riotId).includes(q)))
}

export interface TeamGroup {
  team: TeamRef
  players: PlayerSummary[]
}

// One group per team, in the list's order (standings), a team with no
// player too unless only teams with players are wanted (a search).
export function byTeam(teams: TeamRef[], players: PlayerSummary[], withPlayersOnly: boolean): TeamGroup[] {
  return teams
    .map((team) => ({ team, players: players.filter((p) => p.team?.id === team.id) }))
    .filter((group) => !withPlayersOnly || group.players.length > 0)
}

// Error codes these endpoints return, plus "network" for failed requests.
export type ErrorCode =
  | 'season_not_found'
  | 'player_not_found'
  | 'invalid_player_id'
  | 'invalid_view'
  | 'invalid_limit'
  | 'too_few_champion_games'
  | 'internal'
  | 'network'

const KNOWN_CODES: ErrorCode[] = [
  'season_not_found',
  'player_not_found',
  'invalid_player_id',
  'invalid_view',
  'invalid_limit',
  'too_few_champion_games',
  'internal',
  'network',
]

class PlayersError extends Error {
  readonly code: ErrorCode
  constructor(code: ErrorCode) {
    super(code)
    this.code = code
  }
}

const codeOf = (err: unknown): ErrorCode => (err instanceof PlayersError ? err.code : 'network')

async function getJSON<T>(url: string): Promise<T> {
  let res: Response
  try {
    res = await fetch(url)
  } catch {
    throw new PlayersError('network')
  }
  if (!res.ok) {
    const body: { error?: string } = await res.json().catch(() => ({}))
    throw new PlayersError(KNOWN_CODES.find((c) => c === body.error) ?? 'internal')
  }
  return res.json()
}

// What a page already loaded shows at once. A response older than this is
// also asked again when a page opens, and the page updates in place: a claim
// or an approval made meanwhile shows on the next page, while walking
// between the list and the players stays instant.
const FRESH_MS = 30_000

interface Store<K, T> {
  get: (key: K) => { value: T; at: number } | undefined
  load: (key: K) => Promise<T> // one request at a time per key
}

function store<K, T>(request: (key: K) => Promise<T>): Store<K, T> {
  const values = new Map<K, { value: T; at: number }>()
  const pending = new Map<K, Promise<T>>()
  return {
    get: (key) => values.get(key),
    load: (key) => {
      let p = pending.get(key)
      if (!p) {
        p = request(key).then(
          (value) => {
            values.set(key, { value, at: Date.now() })
            pending.delete(key)
            return value
          },
          (err: unknown) => {
            pending.delete(key) // the next attempt asks again
            throw err
          },
        )
        pending.set(key, p)
      }
      return p
    },
  }
}

const isFresh = (entry: { at: number } | undefined) => entry !== undefined && Date.now() - entry.at < FRESH_MS

// The list page, the player pages and their previous / next buttons all
// read the same list; a profile per player.
const lists = store<undefined, PlayersList>(() => getJSON<PlayersList>('/api/players'))
const profiles = store<number, Profile>((id) => getJSON<Profile>(`/api/players/${id}`))
// The game list's length: the latest 10 (docs/players.md).
const GAMES_SHOWN = 10
// The details panel and its game list: one entry per player, view and
// champion filter ("13:league:Ahri"; "13:league:" for every champion).
const viewKey = (id: number, view: View, champion: string) => `${id}:${view}:${champion}`
const viewQuery = (key: string): [string, URLSearchParams] => {
  const [id, view, champion] = key.split(':')
  const query = new URLSearchParams({ view })
  if (champion) query.set('champion', champion)
  return [id, query]
}
const details = store<string, Details>((key) => {
  const [id, query] = viewQuery(key)
  return getJSON<Details>(`/api/players/${id}/details?${query}`)
})
const games = store<string, GameRow[]>((key) => {
  const [id, query] = viewQuery(key)
  query.set('limit', String(GAMES_SHOWN))
  return getJSON<{ games: GameRow[] }>(`/api/players/${id}/games?${query}`).then((b) => b.games)
})

// Warms the profile of a player the visitor is likely to open next.
export function prefetchProfile(id: number) {
  if (!isFresh(profiles.get(id))) profiles.load(id).catch(() => {}) // a failure shows when the page asks again
}

export type Loadable<T> = { status: 'loading' } | { status: 'error'; code: ErrorCode } | { status: 'ready'; value: T }

// What the store has for key at once, asked again when missing or no longer
// fresh (a failed refresh keeps what was shown); retry asks again.
function useLoadable<K, T>(key: K, from: Store<K, T>): [Loadable<T>, () => void] {
  const [result, setResult] = useState<{ key: K; state: Loadable<T> } | undefined>()
  const [attempt, setAttempt] = useState(0)
  const cached = from.get(key)

  useEffect(() => {
    if (isFresh(cached)) return
    let live = true
    from.load(key).then(
      (value) => live && setResult({ key, state: { status: 'ready', value } }),
      (err: unknown) => live && setResult({ key, state: { status: 'error', code: codeOf(err) } }),
    )
    return () => {
      live = false
    }
  }, [key, cached, from, attempt])

  const retry = useCallback(() => {
    setResult(undefined)
    setAttempt((n) => n + 1)
  }, [])
  if (cached !== undefined) return [{ status: 'ready', value: cached.value }, retry]
  return [result && result.key === key ? result.state : { status: 'loading' }, retry]
}

export function usePlayers(): [Loadable<PlayersList>, () => void] {
  return useLoadable(undefined, lists)
}

export function useProfile(id: number): [Loadable<Profile>, () => void] {
  return useLoadable(id, profiles)
}

// champion: a Data Dragon id, or "" for every champion.
export function useDetails(id: number, view: View, champion = ''): [Loadable<Details>, () => void] {
  return useLoadable(viewKey(id, view, champion), details)
}

export function useGames(id: number, view: View, champion = ''): [Loadable<GameRow[]>, () => void] {
  return useLoadable(viewKey(id, view, champion), games)
}
