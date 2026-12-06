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

// The slot machine's numbers (bets.SlotRules; docs/tavern.md, Slot machine).
export interface SlotRules {
  spin: number
  jackpotSeed: number
  jackpotFeed: number
  jackpotLossShare: number // percent of what the machine takes that goes to the pool
  jackpotDaily: number // the house's growth per full day since the last hit
  big: number
  mid: number
  lose: number
  taxPercent: number
  sivir: number
  pity: number
  chances: [number, number, number, number, number, number, number] // tenths of a percent, prize order below
  nearMissPercent: number
}

export interface Rules {
  startingBalance: number
  minStakePercent: number
  minStake: number
  almsPerRound: number
  loanAmount: number
  loanRepayment: number
  loansPerSeason: number
  slot: SlotRules
}

// One face on a reel.
export type Symbol = 'velkoz' | 'gragas' | 'kaisa' | 'ball' | 'teemo' | 'kaisax' | 'garen' | 'sivir'

// What a spin paid, in the order of SlotRules.chances; none is the rest.
export type Prize = 'jackpot' | 'big' | 'mid' | 'refund' | 'lose' | 'tax' | 'sivir' | 'none'

export interface Spin {
  reels: [Symbol, Symbol, Symbol]
  prize: Prize
  delta: number // the balance's change, the spin's cost included
  credit: number // what the prize paid (positive) or took (negative), before the cost
  free: boolean // the day's free spin
  nearMiss: boolean // a losing spin staged as two of a kind
  jackpot: number // the pool after this spin
  balance: number
  at: string
}

export interface SlotState {
  jackpot: number
  freeSpinReady: boolean
  spins: number
  net: number // what the machine gave the player this season, costs included
  last: Spin[] // newest first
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
  slot: SlotState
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
  'slow_down',
] as const

export type ErrorCode = (typeof CODES)[number] | 'internal' | 'network'

const { call, errorOf } = apiClient(CODES)
export { errorOf }

export const placeBet = (seriesId: number, teamId: number, amount: number) =>
  call<Table>('POST', '/api/tavern/bets', { seriesId, teamId, amount })
export const takeAlms = () => call<Table>('POST', '/api/tavern/alms')
export const takeLoan = () => call<Table>('POST', '/api/tavern/loan')
// One pull of the slot machine's lever: the spin, not the table.
export const spinSlot = () => call<Spin>('POST', '/api/tavern/slot')

// The table after a spin: the spin says what it changed, so no second
// request (which would also mark notifications seen).
export function afterSpin(table: Table, spin: Spin): Table {
  const { slot, wallet } = table
  return {
    ...table,
    wallet: { ...wallet, balance: spin.balance, broke: spin.balance === 0 },
    slot: {
      jackpot: spin.jackpot,
      freeSpinReady: false,
      spins: slot.spins + 1,
      net: slot.net + spin.delta,
      last: [spin, ...slot.last].slice(0, 10),
    },
  }
}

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
