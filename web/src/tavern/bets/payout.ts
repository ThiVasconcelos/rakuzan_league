import type { OpenSeries } from './api'

// What staking stake on teamId would pay back if that team wins, with the
// pools as they stand — they keep moving until the window closes. Mirrors
// the engine (internal/bets, split): the stake back plus a share of the
// other side's pool in proportion to it, floored; in the final, a share of
// the alley pot too. The player's current bet leaves its pool first: a
// change replaces it.
export function payout(series: OpenSeries, teamId: number, stake: number, pot = 0): number {
  const pools = series.sides.map((side) => side.pool - (series.myBet?.teamId === side.teamId ? series.myBet.stake : 0))
  const mine = series.sides.findIndex((side) => side.teamId === teamId)
  const winning = pools[mine] + stake
  if (mine < 0 || stake <= 0 || winning <= 0) return 0
  return stake + Math.floor((pools[1 - mine] * stake) / winning) + Math.floor((pot * stake) / winning)
}
