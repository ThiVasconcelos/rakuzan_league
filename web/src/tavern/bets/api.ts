import { useCallback, useEffect, useState } from 'react'
import { apiClient } from '../../api'

// Shapes of the tavern API — mirror internal/bets (docs/tavern.md, API).
// Teams and series are ids: the season (GET /api/season) names them.

export interface Wallet {
  balance: number
  debt: number // owed to Vel'Koz
  broke: boolean
  loansLeft: number
}

// How settling went, judged on the bet as it stood when the window closed.
export type Outcome = 'pending' | 'won' | 'lost' | 'refunded'

export interface Bet {
  seriesId: number
  teamId: number
  stake: number
  outcome: Outcome
  returned: number // what settling paid back, before Vel'Koz's cut
}

export interface Side {
  teamId: number
  pool: number
  bettors: number
}

export interface OpenSeries {
  seriesId: number
  closesAt: string
  sides: [Side, Side] // team A, then team B
  myBet: Bet | null
  ownTeam?: number // the only side the player may back
  minStake: number // 0: broke, no bet
  maxStake: number
}

export interface Notification {
  kind: 'fine' | string
  amount: number // signed: a fine is negative
  seriesId?: number
  at: string
}

export interface Rich {
  playerId: number
  nickname: string
  balance: number
}

export interface Rules {
  startingBalance: number
  minStakePercent: number
  minStake: number
  almsPerRound: number
  loanAmount: number
  loanRepayment: number
  loansPerSeason: number
}

export interface Table {
  wallet: Wallet
  almsReady: boolean
  series: OpenSeries[]
  nextOpens: string | null
  bets: Bet[]
  notifications: Notification[]
  leaderboard: Rich[]
  pot: number
  rules: Rules
}

// The codes the tavern explains; any other is 'internal', a failed request
// 'network'.
const CODES = [
  'unauthorized',
  'auth_disabled',
  'not_participant',
  'season_not_found',
  'series_not_found',
  'window_closed',
  'sides_undecided',
  'not_a_side',
  'own_team',
  'broke',
  'stake_too_low',
  'stake_too_high',
  'not_broke',
  'no_stage',
  'alms_taken',
  'loan_limit',
] as const

export type ErrorCode = (typeof CODES)[number] | 'internal' | 'network'

const { call, errorOf } = apiClient(CODES)
export { errorOf }

export const placeBet = (seriesId: number, teamId: number, amount: number) =>
  call<Table>('POST', '/api/tavern/bets', { seriesId, teamId, amount })
export const takeAlms = () => call<Table>('POST', '/api/tavern/alms')
export const takeLoan = () => call<Table>('POST', '/api/tavern/loan')

export type TableState =
  | { status: 'loading' }
  | { status: 'error'; code: ErrorCode }
  | { status: 'ready'; table: Table }

// The player's table, loaded once per mount (each time the window opens),
// and the way to show the table a write answered with. The server marks
// notifications seen as it returns them, so every answer adds its own to
// the ones on screen — a request whose answer came late (React's strict
// mode fetches twice) included.
export function useTable(): [TableState, (table: Table) => void, () => void] {
  const [state, setState] = useState<TableState>({ status: 'loading' })
  const [attempt, setAttempt] = useState(0)

  const show = useCallback(
    (table: Table) =>
      setState((prev) => ({
        status: 'ready',
        table:
          prev.status === 'ready' ? { ...table, notifications: [...prev.table.notifications, ...table.notifications] } : table,
      })),
    [],
  )

  useEffect(() => {
    call<Table>('GET', '/api/tavern').then(show, (err: unknown) =>
      setState((prev) => (prev.status === 'ready' ? prev : { status: 'error', code: errorOf(err).code })),
    )
  }, [attempt, show])

  const retry = useCallback(() => {
    setState({ status: 'loading' })
    setAttempt((n) => n + 1)
  }, [])
  return [state, show, retry]
}
