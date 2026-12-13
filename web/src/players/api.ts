import { useCallback, useEffect, useState } from 'react'

// Shapes of the players API (docs/players.md → API) — mirror
// internal/api/players.go and internal/cards (Card v2, Front, Extras,
// Details, game rows).

// The roles in their fixed order, top to support.
export const LANES = ['top', 'jungle', 'mid', 'bot', 'support'] as const
export type Lane = (typeof LANES)[number]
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

// The axes only Riot's own games feed (skillshots, the laning phase): a
// championship game from a typed scoreboard or a client file has none of
// them (docs/riot_data.md, Axes and metrics). While no championship game
// carries them — no tournament codes yet — they leave the radar wherever
// the championship series shows, the ranked series beside it included
// (the user, 2026-12-13: "esconder esses eixos enquanto não temos API de
// torneio", "do gráfico da ranked que compara camp × ranked também").
export const RIOT_ONLY_AXES: readonly Axis[] = ['earlyGame', 'precision', 'evasion']

// radarAxes: the axes a radar shows with these championship series on it —
// all of them, less a Riot-only axis none of the series has a value on.
export function radarAxes(league: (AxisSeries | null | undefined)[]): Axis[] {
  const present = league.filter((s): s is AxisSeries => !!s)
  if (present.length === 0) return [...AXES]
  return AXES.filter((a) => !RIOT_ONLY_AXES.includes(a) || present.some((s) => s.values[a]))
}

// The two radar series and the details panel's two views: ranked games, or
// this season's championship games.
export const VIEWS = ['ranked', 'league'] as const
export type View = (typeof VIEWS)[number]

// The Nota Rakuzan: championship games only (docs/riot_data.md, Nota Rakuzan).
export type OverallStatus = 'no_games' | 'few_games' | 'few_peers' | 'provisional' | 'ok' | 'admin'
export interface Overall {
  value: number | null // 55–99; set while provisional or ok, or an admin's provisional grade (admin)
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
  // The metric's knots at the series' position, from the benchmarks: the
  // values that score 30, 60 and 99 (never the Nota's league-lowest anchor).
  anchors: Anchors | null
}

export interface Anchors {
  floor: number
  typical: number
  excellence: number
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
  logoUrl?: string // the team's image: the players list's teams and a card's own team tell it (internal/cards: Team)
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
  imageUrl?: string // the card image an admin uploaded, in place of the main champion's art
  overall: Overall
}

// Games and wins at one role in one view: the role strip's rows.
export interface RoleGames {
  position: Lane
  games: number
  wins: number
}

// A role's games in a view, 0 when it has none.
export const gamesAt = (roles: RoleGames[], role: Lane | null): RoleGames =>
  roles.find((r) => r.position === role) ?? { position: role ?? 'top', games: 0, wins: 0 }
// Every role's games together, for the overall role.
export const gamesAll = (roles: RoleGames[]): RoleGames =>
  roles.reduce((all, r) => ({ ...all, games: all.games + r.games, wins: all.wins + r.wins }), { position: 'top', games: 0, wins: 0 })

// Where the players page's Funções tab places a player: the role played
// most in this season's championship games, else the roster position,
// else (a free agent) the main ranked role; null: no role yet.
export type RoleSource = 'league' | 'roster' | 'ranked'

export interface PlayerRole {
  position: Lane | null
  source: RoleSource | null
  games: number // at that role: championship games (league), else the card queue's ranked games
  wins: number
  share: number | null // percent of those games played at that role
  champion: Champion | null // the main champion at that role
  also: { position: Lane; share: number } | null // a second role with 20%+ of those games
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
  role: PlayerRole
  radar: FrontRadar | null // the mini card's radar: the series the big card focuses first
}

// A series' scores in radar order (AXES), null where the axis shows
// nothing — the shape alone, for the mini card (design-manual → Mini card).
export interface FrontRadar {
  view: View
  scores: (number | null)[]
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

// A headline tile: one of the four numbers the role is read by
// (internal/cards, beside the position weights), with its reference.
export interface Headline {
  key: string // a metric key: csPerMin, laningLead, epicShare…
  value: number | null // null: not enough games at the role
  unit: Unit
  agg: 'median' | 'mean' | 'rate'
  games: number
  reference: number | null // ranked: the position's typical value; league: the league's mean there
  small: boolean // ranked: under 30 games; league: under 6
}

// Recent form, ranked only: the last games at the role against the season there.
export interface FormBlock {
  key: string // winRate, kda, killParticipation, or the role's first headline
  unit: Unit
  agg: DetailStat['agg']
  recent: number | null
  season: number | null
}

export interface Form {
  recent: number // the window: the last 20 games
  games: number // the season's games at the role
  blocks: FormBlock[]
}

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
  roles: Record<View, RoleGames[]> // the role strip: each view's games per role, whatever role the card sits at
  headlines: Record<View, Headline[]> // the role's tiles per view; [] when the view has none
  form: Form | null // ranked only; null under 40 games at the role
  byLength: ByLength | null // ranked only; null under 40 games at the role
}

// Performance by game length (docs/players.md, Stats views — item 7): the
// role's ranked games in length buckets, each with its win rate and the
// role's first headline tile over them.
export interface ByLength {
  tile: { key: string; unit: Unit; agg: DetailStat['agg'] }
  buckets: LengthBucket[]
}

export interface LengthBucket {
  from: number // minutes, inclusive
  to: number | null // exclusive; null: open-ended
  games: number
  winRate: number | null // percent; null with no game
  value: number | null // the tile over the bucket's games; null with no game, or none knowing it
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
export type GameBadgeKey = 'deathless' | 'pentakill' | 'perfectGame' | 'objectiveSteal' | 'firstBlood'

export interface GameBadge {
  key: GameBadgeKey
  value: number // deathless: the deaths (0); pentakill, objectiveSteal: how many; the rest 1
}

export interface GameRow {
  matchId: string | null // null: a typed scoreboard
  source: 'riot' | 'manual'
  queue: Queue | 'league'
  series: { id: number; game: number; opponent: TeamRef; standIn?: TeamRef } | null // standIn: the team they filled in for (2026-12-13)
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
  badges: GameBadge[] // positive badges the game earned (docs/players.md, Stats views — badges)
  endGold: { lane: number | null; team: number | null } | null // end-of-game gold against the lane opponent and the other team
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
  firstGame: string | null
  minGames: number // the fewest games a queue, an axis or a ranked role needs
  pending?: number // the card queue's matches discovered but not fetched yet: the card is still filling in
}

// GET /api/players/{id}/champions — the champion table at a role and view
// (internal/stats ChampionTable).
export interface ChampionRow extends Champion {
  games: number
  wins: number
  kda: number | null
  csPerMin: number | null
  damagePerMin: number | null
  killParticipation: number | null // percent
  laningLead: number | null // percent of games leaving lane ahead
}

// Ranked lane matchups (docs/players.md, Stats views — item 12).
export interface Matchups {
  position: Lane | null
  games: number // the view's games whose lane opponent is known
  minGames: number
  matchups: Matchup[] // most games first, then by name — never by win rate
}

export interface Matchup {
  champion: Champion
  games: number
  wins: number
}

// Championship stats (item 10): the season's games by role, the champion meta.
export interface ChampionshipStats {
  games: number
  byRole: RoleStats[]
  champions: MetaChampion[] // most games first, then by name
}

export interface RoleStats {
  position: Lane
  lines: number
  players: number
  kills: number
  deaths: number
  assists: number
  csPerMin: number
  damagePerMin: number
  goldPerMin: number
  visionPerMin: number
  killParticipation: number | null
}

export interface MetaChampion {
  champion: Champion
  games: number
  wins: number
  players: number
  positions: { position: Lane; games: number }[]
}

export interface ChampionTable {
  view: View
  status: Details['status']
  queue: Queue | null
  position: Lane | null // the role, or the view's own position
  games: number // the view's games there
  champions: ChampionRow[] // most played first, then by name; [] unless status is ok
  minChampionGames: number // the fewest games that let a row set the details filter: ranked 10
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

export interface RoleGroup {
  position: Lane | null // null: no role yet
  players: PlayerSummary[]
}

export type RoleSort = 'name' | 'overall'

const byName = (a: PlayerSummary, b: PlayerSummary) => a.nickname.localeCompare(b.nickname, 'pt-BR', { sensitivity: 'base' })

// One group per role in fixed order, then "no role yet"; a role with no
// player too unless only groups with players are wanted (a search). By
// name, or by the Nota Rakuzan with the players without one last.
export function byRole(players: PlayerSummary[], sort: RoleSort, withPlayersOnly: boolean): RoleGroup[] {
  const order = (a: PlayerSummary, b: PlayerSummary) =>
    sort === 'overall' ? (b.overall.value ?? -1) - (a.overall.value ?? -1) || byName(a, b) : byName(a, b)
  return [...LANES, null]
    .map((position) => ({ position, players: players.filter((p) => (p.role?.position ?? null) === position).sort(order) })) // an older API sends no role
    .filter((group) => (group.position !== null && !withPlayersOnly) || group.players.length > 0)
}

// Error codes these endpoints return, plus "network" for failed requests.
const KNOWN_CODES = [
  'season_not_found',
  'player_not_found',
  'invalid_player_id',
  'invalid_view',
  'invalid_limit',
  'invalid_position',
  'too_few_champion_games',
  'too_few_role_games',
  'internal',
  'network',
] as const
export type ErrorCode = (typeof KNOWN_CODES)[number]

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
  forget: (key: K) => void // drops what it has: the next read asks again
}

function store<K, T>(request: (key: K) => Promise<T>): Store<K, T> {
  const values = new Map<K, { value: T; at: number }>()
  const pending = new Map<K, Promise<T>>()
  return {
    get: (key) => values.get(key),
    forget: (key) => values.delete(key),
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
// One entry per player, role, view and champion filter, as "13:mid:league:Ahri";
// an empty part is the API's default (the main role, every champion).
const key = (...parts: (string | number)[]) => parts.join(':')
const query = (k: string): [string, URLSearchParams] => {
  const [id, position, view, champion] = k.split(':')
  const q = new URLSearchParams()
  if (view) q.set('view', view)
  if (position) q.set('position', position)
  if (champion) q.set('champion', champion)
  return [id, q]
}
const at = (path: string, q: URLSearchParams) => (q.size > 0 ? `${path}?${q}` : path)

const lists = store<undefined, PlayersList>(() => getJSON<PlayersList>('/api/players'))
const profiles = store<string, Profile>((k) => {
  const [id, q] = query(k)
  return getJSON<Profile>(at(`/api/players/${id}`, q))
})
// The game list's length: the latest 10 (docs/players.md).
const GAMES_SHOWN = 10
const details = store<string, Details>((k) => {
  const [id, q] = query(k)
  return getJSON<Details>(at(`/api/players/${id}/details`, q))
})
// The first page of a game list, with how many games there are in all
// (docs/players.md, Stats views — item 8).
export interface GamesPage {
  games: GameRow[]
  offset: number
  total: number
}

const games = store<string, GamesPage>((k) => {
  const [id, q] = query(k)
  q.set('limit', String(GAMES_SHOWN))
  return getJSON<GamesPage>(at(`/api/players/${id}/games`, q))
})

// The next page of a list, from offset: what "show more" appends.
export function fetchMoreGames(id: number, view: View, role: string, champion: string, offset: number): Promise<GamesPage> {
  const [, q] = query(key(id, role, view, champion))
  q.set('limit', String(GAMES_SHOWN))
  q.set('offset', String(offset))
  return getJSON<GamesPage>(at(`/api/players/${id}/games`, q))
}
const matchupsStore = store<string, Matchups>((k) => {
  const [id, q] = query(k)
  return getJSON<Matchups>(at(`/api/players/${id}/matchups`, q))
})
const championshipStats = store<undefined, ChampionshipStats>(() => getJSON<ChampionshipStats>('/api/championship/stats'))
const championTables = store<string, ChampionTable>((k) => {
  const [id, q] = query(k)
  return getJSON<ChampionTable>(at(`/api/players/${id}/champions`, q))
})

// Warms the profile of a player the visitor is likely to open next.
export function prefetchProfile(id: number, role = '') {
  const k = key(id, role)
  if (!isFresh(profiles.get(k))) profiles.load(k).catch(() => {}) // a failure shows when the page asks again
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

// Records (docs/players.md, Stats views — item 2): a player's best ranked
// games since the API horizon, and the league's in the championship games
// that count. Positive records only.
export const RECORD_KEYS = ['kills', 'assists', 'damage', 'gold', 'csPerMin', 'visionScore', 'pentakills'] as const
export type RecordKey = (typeof RECORD_KEYS)[number]

export interface PlayerRecords {
  since: string // the first ranked game; "" without one
  games: number
  records: PlayerRecord[]
}

export interface PlayerRecord {
  key: RecordKey
  value: number // pentakills: the total, its game the latest one
  game: {
    matchId: string
    queue: Queue
    playedAt: string
    duration: number
    position: Lane | null
    champion: Champion
    win: boolean
  }
}

export interface LeagueRecords {
  records: LeagueRecord[]
}

export interface LeagueRecord {
  key: RecordKey
  value: number
  player: { id: number; slug: string; nickname: string }
  team: TeamRef
  champion: Champion
  position: Lane
  series: { id: number; game: number; opponent: TeamRef }
  playedAt: string
  duration: number
}

// Played together (docs/players.md, Stats views — item 6): shown only when
// the player chose it; partners are those who chose it too.
export interface Together {
  shown: boolean
  players: Partner[]
}

export interface Partner {
  id: number
  slug: string
  nickname: string
  team: TeamRef | null
  games: number
  wins: number
}

const together = store<number, Together>((id) => getJSON<Together>(`/api/players/${id}/together`))

// reload forgets the answer first: the player's own choice changes it.
export function usePlayerTogether(id: number): [Loadable<Together>, () => void] {
  const [state, retry] = useLoadable(id, together)
  const reload = useCallback(() => {
    together.forget(id)
    retry()
  }, [id, retry])
  return [state, reload]
}

// The viewer's own choice, saved on their player (PUT /api/me/settings).
export async function setSharesTeammates(on: boolean): Promise<boolean> {
  try {
    const res = await fetch('/api/me/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sharesTeammates: on }),
    })
    return res.ok
  } catch {
    return false
  }
}

const playerRecords = store<number, PlayerRecords>((id) => getJSON<PlayerRecords>(`/api/players/${id}/records`))
const leagueRecords = store<undefined, LeagueRecords>(() => getJSON<LeagueRecords>('/api/records'))

export function usePlayerRecords(id: number): [Loadable<PlayerRecords>, () => void] {
  return useLoadable(id, playerRecords)
}

export function useLeagueRecords(): [Loadable<LeagueRecords>, () => void] {
  return useLoadable(undefined, leagueRecords)
}

// role: a lane, or "" for the main role; champion: a Data Dragon id, or ""
// for every champion.
export function useProfile(id: number, role = ''): [Loadable<Profile>, () => void] {
  return useLoadable(key(id, role), profiles)
}

export function useDetails(id: number, view: View, role = '', champion = ''): [Loadable<Details>, () => void] {
  return useLoadable(key(id, role, view, champion), details)
}

export function useGames(id: number, view: View, role = '', champion = ''): [Loadable<GamesPage>, () => void] {
  return useLoadable(key(id, role, view, champion), games)
}

export function useChampionTable(id: number, view: View, role = ''): [Loadable<ChampionTable>, () => void] {
  return useLoadable(key(id, role, view), championTables)
}

export function useMatchups(id: number, role = ''): [Loadable<Matchups>, () => void] {
  return useLoadable(key(id, role), matchupsStore)
}

export function useChampionshipStats(): [Loadable<ChampionshipStats>, () => void] {
  return useLoadable(undefined, championshipStats)
}
