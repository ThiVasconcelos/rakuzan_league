import type { Season, Stage } from '../api'
import type { Confirmation, ResultInput } from './api'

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
