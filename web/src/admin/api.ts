import { useCallback, useEffect, useRef, useState } from 'react'
import { apiClient, type Position, type Season } from '../api'
import type { Claim, FreeAgent, PlayerRef, Status, TeamApplication, TeamRef } from '../join/api'
import type { PlayerSummary } from '../players/api'

// Shapes of the admin and president APIs — mirror internal/api/admin.go,
// internal/api/president.go, internal/accounts (rosters.go) and
// internal/league (admin.go).

export interface UserRef {
  id: number
  discordId: string
  name: string
}

export interface RosterPlayer extends PlayerRef {
  slug: string
  riotLinked: boolean // data collection found the Riot account
  position: Position | null
  president: boolean
  status: 'approved' | 'pending' // pending: a president's proposal
  user: UserRef | null // the Discord user linked to the player
  proposedBy: UserRef | null
  proposedAt: string | null
  pendingRiotId: string | null // a president's Riot ID waiting for an admin
  imageUrl: string | null // the card image an admin uploaded
  grade: number | null // an admin's provisional Nota Rakuzan
  balance: number | null // the tavern balance this season; null before the grant
}

export interface Roster {
  team: TeamRef
  players: RosterPlayer[]
}

export interface Proposal extends RosterPlayer {
  team: TeamRef
}

export interface RiotIdRequest {
  id: number
  player: PlayerRef // with the Riot ID on file
  team: TeamRef
  riotId: string // the one asked for
  status: Status
  createdAt: string
  decidedAt: string | null
  user?: UserRef // the president, in admin lists
}

export interface Signing {
  id: number
  player: PlayerRef
  team: TeamRef
  status: Status
  createdAt: string
  decidedAt: string | null
  user?: UserRef // the president, in admin lists
}

// A president's request to drop a player from their roster, pending an admin
// (docs/league_rules.md, Panels).
export interface Release {
  id: number
  player: PlayerRef
  team: TeamRef
  status: Status
  createdAt: string
  decidedAt: string | null
  user?: UserRef // the president, in admin lists
}

// A trade between presidents: offered (from's player) for wanted (to's).
export interface Trade {
  id: number
  from: TeamRef
  to: TeamRef
  offered: PlayerRef
  wanted: PlayerRef
  status: Status // pending the other president, accepted (the admin decides), declined, cancelled, approved, rejected
  krakens: number // the offering president's Krakens on top of the player; 0: none
  createdAt: string
  answeredAt: string | null
  decidedAt: string | null
  user?: UserRef // the offering president, in admin lists
}

export type ConfirmKind = 'schedule' | 'result'

// A president's word on a series, waiting for the other president's.
export interface Confirmation {
  seriesId: number
  teamId: number
  kind: ConfirmKind
  scheduledAt?: string
  scoreA?: number
  scoreB?: number
  createdAt: string
}

export interface Queue {
  claims: (Claim & { user: UserRef })[]
  freeAgents: (FreeAgent & { user?: UserRef })[]
  teamApplications: (TeamApplication & { user: UserRef })[]
  signings: Signing[]
  proposals: Proposal[]
  riotIds: RiotIdRequest[]
  confirmations: Confirmation[]
  releases: Release[]
  trades: Trade[] // accepted by the other president, waiting for the admin
}

export interface AuditEntry {
  id: number
  user: { id: number; name: string }
  action: string // e.g. series.result
  subject: string // e.g. series:12
  detail: Record<string, unknown> | null
  createdAt: string
}

// What a Riot refresh of one player stored.
export interface Refreshed {
  linked: boolean
  ranks: number
  matchIds: number
  matches: number
  complete: boolean // false: the time ran out; the next collection run finishes it
}

export interface PresidentPanel {
  team: Roster
  confirmations: Confirmation[] // on the team's series, both sides'
  signings: Signing[] // newest first
  releases: Release[] // the team's, newest first
  trades: Trade[] // offered or received, newest first
  competitionRunning: boolean // a signing now waits for an admin
}

// A score to record: played, a walkover naming the team that did not show
// up, or a double walkover — neither did, both on zero.
export type ResultInput = { scoreA: number; scoreB: number } | { forfeit: number } | DoubleWalkover
export type DoubleWalkover = { scoreA: 0; scoreB: 0; doubleWalkover: true }
export const DOUBLE_WALKOVER: DoubleWalkover = { scoreA: 0, scoreB: 0, doubleWalkover: true }

// A series of a regular season round as the pairings editor sends the
// whole round: an existing one by id, a new one without; one left out is
// removed (docs/league_rules.md, Changing a round's pairings).
export interface Pairing {
  id?: number
  teamA: number
  teamB: number
}

// Someone who signed in at least once, as the Admins tab lists them
// (internal/auth/admins.go, docs/auth.md → Roles).
export interface TicketHolder {
  number: number
  playerId: number
  nickname: string
  guaranteed: boolean
}

// The tavern's access (docs/tavern.md, Access): the mode a root admin set
// and the season's guests, the pending ones first.
export type TavernMode = 'closed' | 'approval' | 'open'
export interface TavernGuest {
  playerId: number
  userId: number
  name: string // the Discord name
  nickname: string
  status: 'pending' | 'approved' | 'rejected'
  createdAt: string
}
export interface TavernAccessBoard {
  mode: TavernMode
  guests: TavernGuest[]
}

export interface TicketBoard {
  open: boolean
  tickets: TicketHolder[]
}

export interface Member {
  id: number
  discordId: string
  name: string
  avatarUrl: string
  lastLoginAt: string
  admin?: 'root' | 'granted' // absent: not an admin
  grant: { by: { id: number; name: string }; at: string } | null
  player: { id: number; nickname: string; slug: string } | null
}

// The codes the panels explain (docs/auth.md, docs/league_rules.md); any
// other is 'internal', a failed request 'network'.
const CODES = [
  'unauthorized',
  'auth_disabled',
  'forbidden',
  'not_president',
  'season_not_found',
  'series_not_found',
  'outside_week',
  'invalid_score',
  'needs_winner',
  // A round's pairings (docs/league_rules.md, Changing a round's pairings).
  'invalid_stage_id',
  'stage_not_found',
  'not_a_round',
  'invalid_pairings',
  'has_result',
  'has_bets',
  'repeated_matchup',
  'sides_undecided',
  'not_in_series',
  'result_recorded',
  'team_not_found',
  'not_on_roster',
  'entry_pending',
  'request_not_found',
  'signing_not_found',
  'not_free_agent',
  'signing_pending',
  'not_collected',
  'refresh_busy',
  'refresh_cooldown',
  'claim_not_found',
  'free_agent_not_found',
  'application_not_found',
  'player_not_found',
  'not_pending',
  'guest_not_found',
  'player_linked',
  'not_linked',
  'user_linked',
  'invalid_nickname',
  'nickname_taken',
  'invalid_riot_id',
  'riot_id_not_found',
  'riot_account_not_br',
  'riot_id_taken',
  'player_rostered',
  'invalid_position',
  'duplicate_position',
  'riot_unavailable',
  'slow_down',
  'invalid_user_id',
  'user_not_found',
  'root_admin',
  'already_admin',
  'not_granted',
  'own_grant',
  // Championship games (docs/league_rules.md, Championship games).
  'invalid_body',
  'invalid_game_number',
  'invalid_scoreboard',
  'invalid_game_file',
  'game_file_mismatch',
  'invalid_match_id',
  'game_not_found',
  'match_not_found',
  'series_not_played',
  'game_out_of_range',
  'winner_mismatch',
  'match_attached',
  'match_not_custom',
  'match_incomplete',
  'roster_mismatch',
  // Team images (internal/api/teamlogos.go).
  'invalid_image',
  // Managing teams (internal/api/teams.go; docs/league_rules.md).
  'season_started',
  'team_withdrawn',
  'invalid_disposition',
  'invalid_tag',
  'invalid_team_name',
  'invalid_color',
  'tag_taken',
  // Tournament codes and test games (internal/api/tournament.go).
  'invalid_series_id',
  'tournament_off',
  'test_game_not_found',
  'invalid_test_game',
  'invalid_test_game_id',
  'accounts_rejected',
  'match_not_rift',
] as const

export type ErrorCode = (typeof CODES)[number] | 'internal' | 'network'

const { call, errorOf } = apiClient(CODES)

export const codeOf = (err: unknown): ErrorCode => errorOf(err).code

export const getSeason = () => call<Season>('GET', '/api/season')

// Queue decisions by kind: their path under /api/admin.
export type DecisionKind = 'claims' | 'free-agents' | 'team-applications' | 'signings' | 'riot-ids' | 'releases' | 'trades'
export type Verb = 'approve' | 'reject'

export const admin = {
  queue: () => call<Queue>('GET', '/api/admin/queue'),
  rosters: () => call<{ rosters: Roster[] }>('GET', '/api/admin/rosters').then((r) => r.rosters),
  audit: () => call<{ entries: AuditEntry[] }>('GET', '/api/admin/audit').then((r) => r.entries),
  // The tavern's lucky tickets with their holders, and the sale's state.
  tickets: () => call<TicketBoard>('GET', '/api/admin/tavern/tickets'),
  tavernAccess: () => call<TavernAccessBoard>('GET', '/api/admin/tavern/access'),
  setTavernAccess: (mode: TavernMode) => call<void>('PUT', '/api/admin/tavern/access', { mode }), // root admins only
  decideGuest: (playerId: number, approved: boolean) => call<void>('PUT', `/api/admin/tavern/guests/${playerId}`, { approved }),
  setTicketSale: (open: boolean) => call<{ open: boolean; pending: number }>('PUT', '/api/admin/tavern/tickets', { open }),
  decide: (kind: DecisionKind, id: number, verb: Verb) => call<void>('POST', `/api/admin/${kind}/${id}/${verb}`),
  decideProposal: (teamId: number, playerId: number, verb: Verb) =>
    call<void>('POST', `/api/admin/teams/${teamId}/players/${playerId}/${verb}`),
  schedule: (seriesId: number, scheduledAt: string | null) =>
    call<void>('PUT', `/api/admin/series/${seriesId}/schedule`, { scheduledAt }),
  result: (seriesId: number, result: ResultInput) =>
    call<void>('PUT', `/api/admin/series/${seriesId}/result`, 'doubleWalkover' in result ? { doubleWalkover: true } : result),
  clearResult: (seriesId: number) => call<void>('DELETE', `/api/admin/series/${seriesId}/result`),
  pairings: (stageId: number, series: Pairing[], confirmRepeat: boolean) =>
    call<void>('PUT', `/api/admin/stages/${stageId}/pairings`, { series, confirmRepeat }),
  addPlayer: (teamId: number, player: NewPlayer) => call<RosterPlayer>('POST', `/api/admin/teams/${teamId}/players`, player),
  removePlayer: (teamId: number, playerId: number) => call<void>('DELETE', `/api/admin/teams/${teamId}/players/${playerId}`),
  positions: (teamId: number, positions: Positions) => call<void>('PUT', `/api/admin/teams/${teamId}/positions`, { positions }),
  president: (teamId: number, playerId: number) => call<void>('PUT', `/api/admin/teams/${teamId}/president`, { playerId }),
  logo: (teamId: number, png: Blob) => call<void>('PUT', `/api/admin/teams/${teamId}/logo`, png), // teamlogos.go
  playerImage: (playerId: number, png: Blob) => call<void>('PUT', `/api/admin/players/${playerId}/image`, png), // playerimages.go
  removePlayerImage: (playerId: number) => call<void>('DELETE', `/api/admin/players/${playerId}/image`),
  setPlayerGrade: (playerId: number, grade: number) => call<void>('PUT', `/api/admin/players/${playerId}/grade`, { grade }),
  removePlayerGrade: (playerId: number) => call<void>('DELETE', `/api/admin/players/${playerId}/grade`),
  adjustKrakens: (playerId: number, amount: number, reason: string) =>
    call<{ balance: number }>('PUT', `/api/admin/players/${playerId}/krakens`, { amount, reason }),
  removeLogo: (teamId: number) => call<void>('DELETE', `/api/admin/teams/${teamId}/logo`),
  // Managing teams (internal/api/teams.go).
  applications: () =>
    call<{ applications: (TeamApplication & { user: UserRef })[] }>('GET', '/api/admin/team-applications').then((r) => r.applications),
  createTeam: (team: NewTeam) => call<Created>('POST', '/api/admin/teams', team),
  editTeam: (teamId: number, team: TeamInput) => call<void>('PATCH', `/api/admin/teams/${teamId}`, team),
  removeTeam: (teamId: number, players: Record<number, Disposition>) =>
    call<Removal>('POST', `/api/admin/teams/${teamId}/remove`, { players }),
  editPlayer: (playerId: number, nickname: string, riotId: string) =>
    call<void>('PATCH', `/api/admin/players/${playerId}`, { nickname, riotId }),
  refresh: (playerId: number) => call<Refreshed>('POST', `/api/admin/players/${playerId}/refresh`),
  link: (playerId: number, userId: number) => call<void>('PUT', `/api/admin/players/${playerId}/link`, { userId }), // accounts.go
  unlink: (playerId: number) => call<void>('DELETE', `/api/admin/players/${playerId}/link`), // accounts.go
  members: () => call<{ users: Member[] }>('GET', '/api/admin/admins').then((r) => r.users),
  grant: (userId: number) => call<void>('PUT', `/api/admin/admins/${userId}`),
  revoke: (userId: number) => call<void>('DELETE', `/api/admin/admins/${userId}`),
  // Championship games (internal/api/leaguegames.go).
  games: (seriesId: number) =>
    call<{ games: SeriesGame[] }>('GET', `/api/admin/series/${seriesId}/games`).then((r) => r.games),
  saveGame: (seriesId: number, number: number, game: ScoreboardInput) =>
    call<SeriesGame>('PUT', `/api/admin/series/${seriesId}/games/${number}/scoreboard`, game),
  attachMatch: (seriesId: number, number: number, matchId: string) =>
    call<SeriesGame>('PUT', `/api/admin/series/${seriesId}/games/${number}/match`, { matchId }),
  // A game file (docs/league_rules.md, Game files): preview maps it, else it is stored.
  gameFile: (seriesId: number, number: number, file: unknown, preview: boolean, standIns = false) =>
    call<GameFileAnswer>('POST', `/api/admin/series/${seriesId}/games/${number}/file?${preview ? 'preview=1' : ''}${standIns ? '&standIns=1' : ''}`, file),
  deleteGame: (seriesId: number, number: number) => call<void>('DELETE', `/api/admin/series/${seriesId}/games/${number}`),
  champions: () => call<{ champions: ChampionKey[] }>('GET', '/api/admin/champions').then((r) => r.champions),
  // Tournament codes and test games (internal/api/tournament.go;
  // docs/riot_data.md, Tournament codes).
  tournament: () => call<Tournament>('GET', '/api/admin/tournament'),
  seriesCode: (seriesId: number, number: number) =>
    call<NewCode>('POST', `/api/admin/series/${seriesId}/games/${number}/code`, {}),
  testGames: () => call<{ testGames: TestGame[] }>('GET', '/api/admin/test-games').then((r) => r.testGames),
  createTestGame: (game: TestGameInput) => call<TestGame>('POST', '/api/admin/test-games', game),
  testGame: (id: number) => call<TestGame>('GET', `/api/admin/test-games/${id}`),
  deleteTestGame: (id: number) => call<void>('DELETE', `/api/admin/test-games/${id}`),
  testMatch: (id: number, matchId: string) => call<TestGame>('PUT', `/api/admin/test-games/${id}/match`, { matchId }),
  testCode: (id: number) => call<NewCode>('POST', `/api/admin/test-games/${id}/code`, {}),
}

// What tournament codes do on this server: none, Riot's stub (fake codes,
// no real lobby) or the real API.
export type TournamentMode = 'off' | 'stub' | 'real'

export interface Tournament {
  mode: TournamentMode
  providerId: number | null
  tournamentId: number | null
  testTournamentId: number | null
  codes: TournamentCode[] // newest first
}

// A game a code's lobby played; winnerTeamId is a suggestion, never the
// series result; game is the series game holding the match now.
export interface CodeGame {
  matchId: string
  playedAt: string
  complete: boolean
  winnerTeamId: number | null
  attachedAt: string | null
  game: number | null
}

export interface TournamentCode {
  code: string
  mode: TournamentMode
  seriesId: number | null
  game: number | null
  testGameId: number | null
  createdAt: string
  callbackAt: string | null
  checkedAt: string | null
  games: CodeGame[] // oldest first
  superseded: boolean
}

// Someone a new code cannot let in: a player without a linked account, or
// a Riot ID Riot does not know.
export interface Missing {
  playerId: number | null
  nickname: string | null
  riotId: string | null
  teamId: number | null
}

export interface NewCode {
  code: TournamentCode
  missing: Missing[]
}

export interface Participant {
  playerId: number | null
  nickname: string | null
  riotId: string | null
  linked: boolean // Riot knows the account
}

export type Side = 'blue' | 'red'

// A test game's line: a championship line's columns, by side; only league
// players and the Riot IDs the admin named are stored.
export interface TestLine extends GameStats {
  playerId: number | null
  nickname: string | null
  riotId: string | null
  side: Side
  win: boolean
  position: Position | null
  champion: { id: string; name: string }
  killParticipation: number | null
  damageShare: number | null
}

export interface LobbyEvent {
  at: string | null
  type: string
  playerId: number | null
  nickname: string | null
  riotId: string | null
}

export interface TestGame {
  id: number
  name: string
  createdAt: string
  createdBy: { id: number; name: string }
  sides: [Participant[], Participant[]]
  code: TournamentCode | null // the newest
  match: { matchId: string; queueId: number; duration: number; winner: Side; playedAt: string; attachedAt: string } | null
  lines: TestLine[] | null // null in the list
  lobbyEvents: LobbyEvent[] | null // only while the code has played no game, and Riot answered
}

export type TestEntry = { playerId: number } | { riotId: string }

export interface TestGameInput {
  name: string
  sides: [TestEntry[], TestEntry[]]
}

export const president = {
  panel: () => call<PresidentPanel>('GET', '/api/president'),
  schedule: (seriesId: number, scheduledAt: string) =>
    call<{ official: boolean }>('PUT', `/api/president/series/${seriesId}/schedule`, { scheduledAt }),
  result: (seriesId: number, scoreA: number, scoreB: number) =>
    call<{ official: boolean }>('PUT', `/api/president/series/${seriesId}/result`, { scoreA, scoreB }),
  positions: (positions: Positions) => call<void>('PUT', '/api/president/positions', { positions }),
  propose: (player: NewPlayer) => call<RosterPlayer>('POST', '/api/president/players', player),
  withdraw: (playerId: number) => call<void>('DELETE', `/api/president/players/${playerId}`),
  riotId: (playerId: number, riotId: string) =>
    call<RiotIdRequest>('PUT', `/api/president/players/${playerId}/riot-id`, { riotId }),
  sign: (playerId: number) => call<Signing>('POST', '/api/president/signings', { playerId }),
  cancelSigning: (id: number) => call<void>('DELETE', `/api/president/signings/${id}`),
  release: (playerId: number) => call<Release>('POST', '/api/president/releases', { playerId }),
  cancelRelease: (id: number) => call<void>('DELETE', `/api/president/releases/${id}`),
  offerTrade: (playerId: number, toTeamId: number, forPlayerId: number, krakens: number) =>
    call<Trade>('POST', '/api/president/trades', { playerId, toTeamId, forPlayerId, krakens }),
  answerTrade: (id: number, accept: boolean) => call<void>('POST', `/api/president/trades/${id}/${accept ? 'accept' : 'decline'}`),
  cancelTrade: (id: number) => call<void>('DELETE', `/api/president/trades/${id}`),
  // The free agent board: the players list's free agents, with their card front.
  freeAgents: () =>
    call<{ players: PlayerSummary[] }>('GET', '/api/players').then((r) => r.players.filter((p) => p.freeAgent)),
}

// A championship game of a series (docs/league_rules.md, Championship
// games): typed from the post-game screen ('manual') or attached from a
// Riot match. The shares are percentages, null when the team total is 0.
export interface SeriesGame {
  number: number
  source: 'manual' | 'riot'
  matchId: string | null
  blueTeamId: number
  winnerTeamId: number
  duration: number // seconds
  playedAt: string
  players: GameLine[] // blue side first, by lane
}

export interface GameStats {
  kills: number
  deaths: number
  assists: number
  cs: number
  gold: number
  damage: number // to champions
  visionScore: number
}

export interface GameLine extends GameStats {
  playerId: number
  nickname: string
  teamId: number
  position: Position
  champion: { id: string; name: string }
  killParticipation: number | null
  damageShare: number | null
  standIn: boolean // filled in for the team this game, off its roster (2026-12-13)
}

// A game file's answer: the game as it would be (or was) stored and the
// problems that keep it from being stored.
export interface GameFileAnswer {
  game: SeriesGame
  // stand_in: a registered player off both rosters who filled in for teamId; it holds the save until confirmed.
  problems: { code: 'unknown_player' | 'side_mixed' | 'position_clash' | 'lines_count' | 'duration' | 'stand_in'; riotId: string; nickname?: string; teamId?: number }[]
  saved: boolean
}

// A typed scoreboard: playedAt null takes the series' agreed time.
export interface ScoreboardInput {
  blueTeamId: number
  winnerTeamId: number
  duration: number
  playedAt: string | null
  players: (GameStats & { playerId: number; teamId: number; position: Position; championId: number })[]
}

// A champion for the scoreboard's picker: key is the championId.
export interface ChampionKey {
  key: number
  id: string
  name: string
}

export interface NewPlayer {
  nickname: string
  riotId: string
  position: Position | ''
}

// Managing teams (docs/league_rules.md, Managing teams; internal/league/teams.go).
export interface TeamInput {
  tag: string
  name: string
  color: string
}

// A team to create: players by Riot ID, approved free agents by player id
// with their position, and the approved team application it comes from (0:
// none).
export interface NewTeam extends TeamInput {
  players: NewPlayer[]
  freeAgents: { playerId: number; position: Position | '' }[]
  applicationId: number
}

// The new team's id and the players by Riot ID the roster flow refused, by
// their index in the body: the team exists without them.
export interface Created {
  id: number
  failed: { index: number; error: string }[]
}

// What becomes of a player when their team is removed.
export type Disposition = 'remove' | 'free_agent'

// What a removal did: a withdrawal (the team stays, its remaining series
// walkovers) or a deletion (the team and its series gone), and how many
// series it touched.
export interface Removal {
  withdrawn: boolean
  series: number
}

// Positions by player id; '' unsets one.
export type Positions = Record<number, Position | ''>

export type Loadable<T> = { status: 'loading' } | { status: 'error'; code: ErrorCode } | { status: 'ready'; value: T }

// Loads once on mount (once enabled); reload asks again and keeps what is
// shown until the new answer lands, so a write never flashes the page. A
// failed reload keeps the last answer. load must be stable: a module-level
// function.
// Keeps a loaded value fresh while the page is open (the user, 2026-12-06:
// "a fila só atualiza se eu atualizar a página"): reload runs every
// `every` ms while the tab is visible, and again the moment the tab comes
// back into view or the window is focused. Off while enabled is false.
export function useRefreshing(reload: () => Promise<void>, every = 30_000, enabled = true) {
  useEffect(() => {
    if (!enabled) return
    const tick = () => {
      if (document.visibilityState === 'visible') void reload()
    }
    const id = window.setInterval(tick, every)
    document.addEventListener('visibilitychange', tick)
    window.addEventListener('focus', tick)
    return () => {
      window.clearInterval(id)
      document.removeEventListener('visibilitychange', tick)
      window.removeEventListener('focus', tick)
    }
  }, [reload, every, enabled])
}

export function useLoad<T>(load: () => Promise<T>, enabled = true): [Loadable<T>, () => Promise<void>] {
  const [state, setState] = useState<Loadable<T>>({ status: 'loading' })
  const latest = useRef(0)

  const reload = useCallback(async () => {
    const request = ++latest.current
    try {
      const value = await load()
      if (request === latest.current) setState({ status: 'ready', value })
    } catch (err) {
      if (request === latest.current)
        setState((prev) => (prev.status === 'ready' ? prev : { status: 'error', code: codeOf(err) }))
    }
  }, [load])

  useEffect(() => {
    if (enabled) void reload()
  }, [enabled, reload])

  return [state, reload]
}
