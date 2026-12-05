import { useCallback, useEffect, useState } from 'react'

// Shapes of GET /api/players and GET /api/players/{id} — mirror
// internal/api/players.go and internal/cards (Card, Front, Extras).

export type Lane = 'top' | 'jungle' | 'mid' | 'bot' | 'support'
export type CardStatus = 'ok' | 'no_riot_account' | 'not_enough_data'
export type Queue = 'solo' | 'flex'

// Radar axes in their fixed order (docs/league_rules.md, Player cards).
export const AXES = ['fighting', 'damage', 'survival', 'farming', 'vision', 'earlyGame', 'precision', 'evasion'] as const
export type Axis = (typeof AXES)[number]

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
  | { kind: 'axis'; axis: Axis; value: number }
  | { kind: 'champion'; champion: Champion; games: number; winRate: number }
  | { kind: 'pentakills'; count: number }

// The card keeps the position under player.
export interface Card extends Omit<CardFront, 'position'> {
  player: { id: number; nickname: string; riotId: string | null; position: Lane | null; team: TeamRef | null }
  games: number
  axes: { ranked: Record<Axis, number | null>; league: Record<Axis, number | null> | null }
  axesGames: number
  axesPeers: number
  topChampions: ChampionStats[]
  highlights: Highlight[]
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
export type ErrorCode = 'season_not_found' | 'player_not_found' | 'invalid_player_id' | 'internal' | 'network'

const KNOWN_CODES: ErrorCode[] = ['season_not_found', 'player_not_found', 'invalid_player_id', 'internal', 'network']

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
