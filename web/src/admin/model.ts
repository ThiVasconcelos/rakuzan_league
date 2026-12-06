import type { Season, Stage } from '../api'
import type { Confirmation, Pairing, ResultInput, TournamentCode } from './api'

// Every valid score of a best-of, team A's sweep first: BO3 gives 2–0,
// 2–1, 1–2, 0–2.
export function scoresOf(bestOf: number): { scoreA: number; scoreB: number }[] {
  const need = Math.floor(bestOf / 2) + 1
  const losses = Array.from({ length: need }, (_, i) => i)
  return [
    ...losses.map((lose) => ({ scoreA: need, scoreB: lose })),
    ...losses.toReversed().map((lose) => ({ scoreA: lose, scoreB: need })),
  ]
}

// The score the detected winners of a series' code games make, every code's
// complete games counted (docs/riot_data.md, Tournament codes): a
// suggestion, never the result. full: it has the wins the best-of needs.
export function codesScore(codes: TournamentCode[], teamA: number, teamB: number, bestOf: number) {
  const games = codes.flatMap((c) => c.games).filter((g) => g.complete)
  const scoreA = games.filter((g) => g.winnerTeamId === teamA).length
  const scoreB = games.filter((g) => g.winnerTeamId === teamB).length
  const need = Math.floor(bestOf / 2) + 1
  return { scoreA, scoreB, full: Math.max(scoreA, scoreB) === need && Math.min(scoreA, scoreB) < need }
}

// Whether two results are the same: the same score, or the same no-show.
export function sameResult(a: ResultInput | null, b: ResultInput | null): boolean {
  if (a === null || b === null) return false
  if ('forfeit' in a || 'forfeit' in b) return 'forfeit' in a && 'forfeit' in b && a.forfeit === b.forfeit
  if ('doubleWalkover' in a || 'doubleWalkover' in b) return 'doubleWalkover' in a && 'doubleWalkover' in b
  return a.scoreA === b.scoreA && a.scoreB === b.scoreB
}

// The series and kinds where both presidents gave a word and the words
// differ: equal ones would have been official at once.
export function disputed(words: Confirmation[]): { seriesId: number; kind: Confirmation['kind'] }[] {
  const seen = new Set<string>()
  const out: { seriesId: number; kind: Confirmation['kind'] }[] = []
  for (const w of words) {
    const key = `${w.seriesId}-${w.kind}`
    if (seen.has(key)) out.push({ seriesId: w.seriesId, kind: w.kind })
    else seen.add(key)
  }
  return out
}

export function findSeries(season: Season, seriesId: number) {
  for (const stage of season.stages) {
    const series = stage.series.find((s) => s.id === seriesId)
    if (series) return { stage, series }
  }
  return undefined
}

// Stages to work on first: this week's, then those with a series still
// open, by date; the closed stages last. today is "YYYY-MM-DD" in the
// season's timezone.
export function workOrder(stages: Stage[], today: string): Stage[] {
  const open = (st: Stage) => st.series.some((s) => s.scoreA === null)
  const thisWeek = (st: Stage) => st.startsOn <= today && today <= st.weekendEnds
  return stages.toSorted(
    (a, b) =>
      Number(thisWeek(b)) - Number(thisWeek(a)) || Number(open(b)) - Number(open(a)) || a.startsOn.localeCompare(b.startsOn),
  )
}

// The same two teams, in either order: the order of a series' sides means
// nothing (docs/league_rules.md, Changing a round's pairings).
export const sameMatchup = (a: number | null, b: number | null, c: number | null, d: number | null) =>
  (a === c && b === d) || (a === d && b === c)

// What a round's draft breaks, as the server checks it: size, the series
// count the free teams need (⌊free ÷ 2⌋) when the draft has another; the
// rows with a side not picked or a team against itself; the teams in more
// than one row. bye: the teams in none. teamIds are the teams still
// playing; a row with a withdrawn team (its walkover) stays as it is and
// takes its opponent out of the count (docs/league_rules.md, Managing teams).
export interface RoundCheck {
  size: number | null
  unpicked: number[]
  self: number[]
  twice: number[]
  bye: number[]
}

export function checkRound(rows: Pairing[], teamIds: number[], withdrawn: number[] = []): RoundCheck {
  const fixed = (r: Pairing) => withdrawn.includes(r.teamA) || withdrawn.includes(r.teamB)
  const busy = rows.filter(fixed).flatMap((r) => [r.teamA, r.teamB]).filter((team) => teamIds.includes(team))
  const need = Math.floor((teamIds.length - busy.length) / 2)
  const paired = rows.filter((r) => !fixed(r))
  const rowsWith = (team: number) => rows.filter((r) => r.teamA === team || r.teamB === team).length
  return {
    size: paired.length === need ? null : need,
    unpicked: rows.flatMap((r, i) => (r.teamA === 0 || r.teamB === 0 ? [i] : [])),
    self: rows.flatMap((r, i) => (r.teamA !== 0 && r.teamA === r.teamB ? [i] : [])),
    twice: teamIds.filter((team) => rowsWith(team) > 1),
    bye: teamIds.filter((team) => rowsWith(team) === 0),
  }
}

export const roundOk = (c: RoundCheck) =>
  c.size === null && c.unpicked.length === 0 && c.self.length === 0 && c.twice.length === 0

// Whether the draft changes the round: a series removed, added or given
// other teams.
export const roundChanged = (stage: Stage, rows: Pairing[]) =>
  rows.length !== stage.series.length ||
  rows.some((r) => {
    const s = stage.series.find((x) => x.id === r.id)
    return !s || !sameMatchup(s.teamA, s.teamB, r.teamA, r.teamB)
  })

// The matchups the draft's new or changed series take that another round
// already holds, with that round.
export function repeatsOf(stages: Stage[], stage: Stage, rows: Pairing[]) {
  return rows.flatMap((r) => {
    const was = stage.series.find((s) => s.id === r.id)
    if (was && sameMatchup(was.teamA, was.teamB, r.teamA, r.teamB)) return []
    return stages
      .filter((st) => st.kind === 'round' && st.id !== stage.id)
      .filter((st) => st.series.some((s) => sameMatchup(s.teamA, s.teamB, r.teamA, r.teamB)))
      .map((st) => ({ teamA: r.teamA, teamB: r.teamB, stage: st }))
  })
}
