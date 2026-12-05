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
  competitionRunning: boolean // a signing now waits for an admin
}

// A score to record: played, or a walkover naming the team that did not show up.
export type ResultInput = { scoreA: number; scoreB: number } | { forfeit: number }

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
  'claim_not_found',
  'free_agent_not_found',
  'application_not_found',
  'player_not_found',
  'not_pending',
  'player_linked',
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
] as const

export type ErrorCode = (typeof CODES)[number] | 'internal' | 'network'

const { call, errorOf } = apiClient(CODES)

export const codeOf = (err: unknown): ErrorCode => errorOf(err).code

export const getSeason = () => call<Season>('GET', '/api/season')

// Queue decisions by kind: their path under /api/admin.
export type DecisionKind = 'claims' | 'free-agents' | 'team-applications' | 'signings' | 'riot-ids'
export type Verb = 'approve' | 'reject'

export const admin = {
  queue: () => call<Queue>('GET', '/api/admin/queue'),
  rosters: () => call<{ rosters: Roster[] }>('GET', '/api/admin/rosters').then((r) => r.rosters),
  audit: () => call<{ entries: AuditEntry[] }>('GET', '/api/admin/audit').then((r) => r.entries),
  decide: (kind: DecisionKind, id: number, verb: Verb) => call<void>('POST', `/api/admin/${kind}/${id}/${verb}`),
  decideProposal: (teamId: number, playerId: number, verb: Verb) =>
    call<void>('POST', `/api/admin/teams/${teamId}/players/${playerId}/${verb}`),
  schedule: (seriesId: number, scheduledAt: string | null) =>
    call<void>('PUT', `/api/admin/series/${seriesId}/schedule`, { scheduledAt }),
  result: (seriesId: number, result: ResultInput) => call<void>('PUT', `/api/admin/series/${seriesId}/result`, result),
  clearResult: (seriesId: number) => call<void>('DELETE', `/api/admin/series/${seriesId}/result`),
  addPlayer: (teamId: number, player: NewPlayer) => call<RosterPlayer>('POST', `/api/admin/teams/${teamId}/players`, player),
  removePlayer: (teamId: number, playerId: number) => call<void>('DELETE', `/api/admin/teams/${teamId}/players/${playerId}`),
  positions: (teamId: number, positions: Positions) => call<void>('PUT', `/api/admin/teams/${teamId}/positions`, { positions }),
  president: (teamId: number, playerId: number) => call<void>('PUT', `/api/admin/teams/${teamId}/president`, { playerId }),
  editPlayer: (playerId: number, nickname: string, riotId: string) =>
    call<void>('PATCH', `/api/admin/players/${playerId}`, { nickname, riotId }),
  refresh: (playerId: number) => call<Refreshed>('POST', `/api/admin/players/${playerId}/refresh`),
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
  // The free agent board: the players list's free agents, with their card front.
  freeAgents: () =>
    call<{ players: PlayerSummary[] }>('GET', '/api/players').then((r) => r.players.filter((p) => p.freeAgent)),
}

export interface NewPlayer {
  nickname: string
  riotId: string
  position: Position | ''
}

// Positions by player id; '' unsets one.
export type Positions = Record<number, Position | ''>

export type Loadable<T> = { status: 'loading' } | { status: 'error'; code: ErrorCode } | { status: 'ready'; value: T }

// Loads once on mount (once enabled); reload asks again and keeps what is
// shown until the new answer lands, so a write never flashes the page. A
// failed reload keeps the last answer. load must be stable: a module-level
// function.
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
