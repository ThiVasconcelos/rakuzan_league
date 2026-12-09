import { useCallback, useEffect, useState } from 'react'
import { apiClient } from '../../api'
import type { Me } from '../../auth/useMe'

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
  odds: number // locked when placed, in hundredths (190 = 1.90×)
  outcome: Outcome
  returned: number // what settling paid back, before Vel'Koz's cut
}

export interface Side {
  teamId: number
  pool: number
  bettors: number
  odds: number // what a bet placed now would get, in hundredths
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
  tickets: number // lucky tickets held
  total: number // balance + tickets × rules.ticket.price: the rank
}

// The slot machine's numbers (bets.SlotRules; docs/tavern.md, Slot machine).
export interface SlotRules {
  spin: number // per coin
  maxCoins: number
  jackpotSeed: number
  jackpotFeed: number
  jackpotLossShare: number // percent of what the machine takes that goes to the pool
  jackpotDaily: number // the house's growth per full day the week's pot ran
  big: number // per coin
  mid: number // per coin
  small: number // per coin: Teemo, plain Kai'Sa
  taxPercent: number
  taxGold: number // golden Garen: of the balance
  sivir: number
  bonusSpins: number // three Rengar
  pity: number
  // Hundredths of a percent, one coin then MAX: jackpot (three Vel'Koz), big, mid, refund, rengar, small, tax, sivir, taxgold.
  chances: [number, number, number, number, number, number, number, number, number]
  maxChances: [number, number, number, number, number, number, number, number, number]
  pairPercent: number
  pairWeights: [number, number, number, number, number, number, number]
  maxTimes: number // MAX: every three of a kind pays or takes this many times
  pairThirdPercent: number // one coin: two golden Kai'Sa pay this percent of three
  pairShare: number // at max coins: a good pair pays this percent of three
  pairPenaltyTimes: number // at max coins: a bad pair takes this many times the plain penalty
  pairVelkoz: number // at max coins: two Vel'Koz, fixed
  maxVelkoz: number // at max coins: three Vel'Koz, fixed, taken off the week's pot
  jackpotCap: number // one coin: the most a jackpot hit pays
}

export interface Rules {
  startingBalance: number
  minStakePercent: number
  minStake: number
  almsAmount: number // Samira's alms: to whoever has under almsBelow, every almsEveryDays
  almsBelow: number
  almsEveryDays: number
  arenaCtaBelow: number // under it the tavern sends the player to work in the arena
  slot: SlotRules
  ticket: TicketRules
  arena: { prize: number; kleptoStake: number; kleptoPrize: number } // Gnar Fu's money (docs/arena.md)
  odds: { scale: number; marginPercent: number; crowdPercent: number; min: number; max: number } // the house's odds
}

// One face on a reel.
export type Symbol = 'velkoz' | 'gragas' | 'kaisa' | 'rengar' | 'ball' | 'teemo' | 'kaisax' | 'garen' | 'gareng' | 'sivir'

// What a spin paid: three of a kind, a pair of one symbol, or nothing.
export type Three = 'jackpot' | 'velkoz' | 'big' | 'mid' | 'refund' | 'rengar' | 'small' | 'tax' | 'sivir' | 'taxgold'
export type Prize = Three | `pair-${Symbol}` | 'none'

export const pairOf = (prize: Prize): Symbol | null => (prize.startsWith('pair-') ? (prize.slice(5) as Symbol) : null)

export interface Spin {
  reels: [Symbol, Symbol, Symbol]
  prize: Prize
  coins: number
  cost: number // what the spin took (0 when free)
  delta: number // the balance's change, the cost included
  credit: number // what the prize paid (positive) or took (negative), before the cost
  free: boolean // the day's free spin
  bonus: boolean // one of Rengar's free spins
  bonusLeft: number // Rengar's spins still to play after this one
  jackpot: number // this week's pot after the spin
  balance: number
  at: string
}

// A closed week's pot waiting in the queue: the next hit takes the oldest.
export interface Jackpot {
  week: string // the week's Monday 00:00
  amount: number
}

export interface SlotState {
  jackpot: number // this week's pot
  queue: Jackpot[] // closed weeks' pots unclaimed, oldest first
  freeSpinReady: boolean
  bonusLeft: number // Rengar's spins to play
  bonusCoins: number // at these coins
  spins: number
  net: number // what the machine gave the player this season, costs included
  last: Spin[] // newest first
}

// A lucky ticket (docs/tavern.md): a number only, never a prize.
export interface Ticket {
  number: number
  guaranteed: boolean // the free one, for playing the championship
  at: string
}

export interface TicketsState {
  saleOpen: boolean
  freeToPick: boolean // played the championship, the sale opened, the free ticket's number still to choose
  mine: Ticket[]
  sold: number
  holders: number
}

export interface TicketRules {
  price: number
  numberFrom: number
  numberTo: number
  maxPerBuy: number
}

export interface Table {
  playerId: number // whose table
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
  tickets: TicketsState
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
  'slow_down',
  'invalid_coins',
  'sale_closed',
  'tavern_closed',
  'invalid_tickets',
  'numbers_out',
  'no_free_ticket',
  'invalid_number',
  'number_taken',
] as const

export type ErrorCode = (typeof CODES)[number] | 'internal' | 'network'

const { call, errorOf } = apiClient(CODES)
export { errorOf }

export const placeBet = (seriesId: number, teamId: number, amount: number) =>
  call<Table>('POST', '/api/tavern/bets', { seriesId, teamId, amount })
export const takeAlms = () => call<Table>('POST', '/api/tavern/alms')
// Lucky tickets bought: the table, the new numbers in it.
export const buyTickets = (count: number) => call<Table>('POST', '/api/tavern/tickets', { count })
// The free ticket, with the number its holder chose.
export const pickFreeTicket = (number: number) => call<Table>('POST', '/api/tavern/tickets/free', { number })
// One pull of the slot machine's lever with coins in: the spin, not the table.
export const spinSlot = (coins: number) => call<Spin>('POST', '/api/tavern/slot', { coins })

// The season's access mode and the viewer's seat (docs/tavern.md, Access).
export type TavernAccess = Me['tavern']

// Asks for a guest seat: seated at once when the tavern is open, pending
// an admin under approval; 409 tavern_closed otherwise.
export const requestSeat = () => call<TavernAccess>('POST', '/api/tavern/access')

// The table after a spin: the spin says what it changed (the wallet, the
// machine, the player's row among the rich), so no second request (which
// would also mark notifications seen).
export function afterSpin(table: Table, spin: Spin): Table {
  const { slot, wallet } = table
  const leaderboard = table.leaderboard
    .map((row) => (row.playerId === table.playerId ? { ...row, balance: spin.balance } : row))
    .sort((a, b) => b.balance - a.balance)
  return {
    ...table,
    wallet: { ...wallet, balance: spin.balance, broke: spin.balance === 0 },
    leaderboard,
    slot: {
      jackpot: spin.jackpot,
      // A hit took the oldest queued pot, if any was queued.
      queue: spin.prize === 'jackpot' ? slot.queue.slice(1) : slot.queue,
      freeSpinReady: false,
      bonusLeft: spin.bonusLeft,
      bonusCoins: spin.coins,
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
