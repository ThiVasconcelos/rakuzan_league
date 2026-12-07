import type { OpenSeries } from './api'

// What staking stake on teamId pays back if that team wins: stake × the
// side's odds, floored (the house pays; the odds lock when the bet is
// placed) — in the final, a share of the alley pot too, in proportion to
// the winning stakes as they stand. Mirrors the engine (internal/bets,
// odds.go and op.pay).
export function payout(series: OpenSeries, teamId: number, stake: number, pot = 0): number {
  const mine = series.sides.findIndex((side) => side.teamId === teamId)
  if (mine < 0 || stake <= 0) return 0
  const side = series.sides[mine]
  const pools = series.sides.map((s) => s.pool - (series.myBet?.teamId === s.teamId ? series.myBet.stake : 0))
  const winning = pools[mine] + stake
  return Math.floor((stake * side.odds) / 100) + (winning > 0 ? Math.floor((pot * stake) / winning) : 0)
}

// Odds as the screen writes them: "1,90×".
export function formatOdds(odds: number, language: string): string {
  return new Intl.NumberFormat(language, { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(odds / 100) + '×'
}
