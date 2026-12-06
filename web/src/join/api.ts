import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { apiClient, type Position } from '../api'
import { formatDateTime } from '../format'

// Shapes of the accounts API — mirror internal/accounts (docs/auth.md,
// Accounts API).

export type Status = 'pending' | 'approved' | 'rejected' | 'cancelled' | 'signed' | 'accepted' | 'declined'

export interface PlayerRef {
  id: number
  nickname: string
  riotId: string | null
}

// No text color here: team-color.js derives it.
export interface TeamRef {
  id: number
  tag: string
  name: string
  color: string
}

// The icon check: set profile icon iconId before expiresAt.
export interface Challenge {
  iconId: number
  expiresAt: string
}

export interface Claim {
  id: number
  player: PlayerRef
  team: TeamRef | null
  status: Status
  method: 'admin' | 'icon' | null
  iconCheck: boolean // Riot is on and the player's account is known
  icon: Challenge | null // the latest challenge, while pending
  createdAt: string
  decidedAt: string | null
  requestedRiotId: string | null // the Riot ID the claimant gave for a player without one, pending the admin
  iconLinks: boolean // passing the icon check links at once (a rostered player with a registered account); else it proves
  proven: boolean // the icon check passed, the admin still decides
}

export interface FreeAgent {
  player: PlayerRef
  status: Status
  createdAt: string
  decidedAt: string | null
  iconCheck: boolean // a pending registration can prove its account with the icon
  icon: Challenge | null
  proven: boolean
}

export interface ApplicationPlayer {
  nickname: string
  riotId: string
  position: Position
}

export interface TeamApplication {
  id: number
  tag: string
  name: string
  color: string
  players: ApplicationPlayer[]
  status: Status
  createdAt: string
  decidedAt: string | null
}

export interface Requests {
  claims: Claim[] // newest first
  freeAgent: FreeAgent | null
  teamApplications: TeamApplication[] // newest first
  timezone: string // the season's: request times show in it
}

// The codes the join page explains (docs/auth.md); any other is 'internal',
// a failed request 'network'.
const CODES = [
  'season_not_found',
  'player_not_found',
  'claim_not_found',
  'not_pending',
  'not_claimable',
  'player_linked',
  'user_linked',
  'claim_pending',
  'no_riot_account',
  'no_icon_challenge',
  'icon_challenge_expired',
  'icon_mismatch',
  'invalid_nickname',
  'nickname_taken',
  'invalid_riot_id',
  'riot_id_not_found',
  'riot_account_not_br',
  'riot_id_taken',
  'player_rostered',
  'already_registered',
  'invalid_tag',
  'invalid_team_name',
  'invalid_color',
  'tag_taken',
  'roster_size',
  'invalid_position',
  'duplicate_nickname',
  'duplicate_riot_id',
  'duplicate_position',
  'application_pending',
  'riot_unavailable',
  'slow_down',
  'unauthorized',
  'auth_disabled',
] as const

export type ErrorCode = (typeof CODES)[number] | 'internal' | 'network'

const { call, errorOf } = apiClient(CODES)
export { errorOf }

export const createClaim = (playerId: number, riotId = '') => call<Claim>('POST', '/api/claims', { playerId, riotId })
export const cancelClaim = (id: number) => call<void>('DELETE', `/api/claims/${id}`)
export const drawIcon = (id: number) => call<Challenge>('POST', `/api/claims/${id}/icon`)
export const verifyClaim = (id: number) => call<Claim>('POST', `/api/claims/${id}/verify`)
export const drawFreeAgentIcon = () => call<Challenge>('POST', '/api/free-agents/icon')
export const verifyFreeAgent = () => call<FreeAgent>('POST', '/api/free-agents/verify')
export const registerFreeAgent = (nickname: string, riotId: string) =>
  call<FreeAgent>('POST', '/api/free-agents', { nickname, riotId })
export const applyTeam = (application: Pick<TeamApplication, 'tag' | 'name' | 'color' | 'players'>) =>
  call<TeamApplication>('POST', '/api/team-applications', application)

export type RequestsState =
  | { status: 'loading' }
  | { status: 'error'; code: ErrorCode }
  | { status: 'ready'; requests: Requests }

// The signed-in user's requests; reload after sending or deciding one. A
// reload keeps the last answer on screen until the new one lands.
export function useRequests(): [RequestsState, () => void] {
  const [state, setState] = useState<RequestsState>({ status: 'loading' })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let live = true
    call<Requests>('GET', '/api/me/requests').then(
      (requests) => live && setState({ status: 'ready', requests }),
      (err: unknown) => live && setState((prev) => (prev.status === 'ready' ? prev : { status: 'error', code: errorOf(err).code })),
    )
    return () => {
      live = false
    }
  }, [attempt])

  const reload = useCallback(() => setAttempt((n) => n + 1), [])
  return [state, reload]
}

// When a request was sent or decided, in the season's timezone, like every
// time on the site.
export function useWhen(timeZone: string): (iso: string) => string {
  const { i18n } = useTranslation()
  return (iso) => formatDateTime(iso, i18n.language, timeZone)
}
