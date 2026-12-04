import { useCallback, useEffect, useState } from 'react'

// Shape of GET /api/season — mirrors internal/api/season_view.go.

export type StageKind = 'round' | 'semifinal' | 'final'
export type Position = 'top' | 'jungle' | 'mid' | 'bot' | 'support' | 'substitute'
export type Qualification = 'final' | 'semifinal' | 'eliminated'
export type Slot = 'rank_1' | 'rank_2' | 'rank_3' | 'semifinal_winner'
export type SeriesStatus =
  | 'awaiting_schedule'
  | 'scheduled'
  | 'awaiting_result'
  | 'walkover_overdue'
  | 'finished'
  | 'walkover'

export interface Season {
  slug: string
  name: string
  timezone: string
  reserveDay?: string
  breaks: Break[]
  progress: { closed: number; total: number }
  teams: Team[]
  standings: Standing[]
  stages: Stage[]
}

export interface Break {
  startsOn: string
  endsOn: string
}

export interface Team {
  id: number
  tag: string
  name: string
  color: string
  textColor: string
  roster: RosterEntry[]
}

export interface RosterEntry {
  playerId: number
  nickname: string
  position?: Position
  president: boolean
}

export interface Standing {
  teamId: number
  rank: number
  played: number
  won: number
  lost: number
  gamesWon: number
  gamesLost: number
  gameDiff: number
  points: number
  qualification: Qualification
}

export interface Stage {
  id: number
  kind: StageKind
  number: number
  bestOf: number
  startsOn: string
  schedulingEnds: string
  weekendStarts: string
  weekendEnds: string
  series: Series[]
}

export interface Series {
  id: number
  teamA: number | null
  teamB: number | null
  slotA?: Slot
  slotB?: Slot
  scheduledAt: string | null
  status: SeriesStatus
  scoreA: number | null
  scoreB: number | null
  winnerId: number | null
}

// Error codes the API returns, plus "network" for failed requests.
export type ErrorCode = 'season_not_found' | 'internal' | 'network'

const KNOWN_CODES: ErrorCode[] = ['season_not_found', 'internal', 'network']

class ApiError extends Error {
  readonly code: ErrorCode
  constructor(code: ErrorCode) {
    super(code)
    this.code = code
  }
}

async function fetchSeason(signal: AbortSignal): Promise<Season> {
  let res: Response
  try {
    res = await fetch('/api/season', { signal })
  } catch (err) {
    if (signal.aborted) throw err
    throw new ApiError('network')
  }
  if (!res.ok) {
    const body: { error?: string } = await res.json().catch(() => ({}))
    const code = KNOWN_CODES.find((c) => c === body.error) ?? 'internal'
    throw new ApiError(code)
  }
  return res.json()
}

export type SeasonState =
  | { status: 'loading' }
  | { status: 'error'; code: ErrorCode }
  | { status: 'ready'; season: Season }

export function useSeason(): [SeasonState, () => void] {
  const [state, setState] = useState<SeasonState>({ status: 'loading' })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    fetchSeason(controller.signal).then(
      (season) => setState({ status: 'ready', season }),
      (err: unknown) => {
        if (controller.signal.aborted) return
        setState({ status: 'error', code: err instanceof ApiError ? err.code : 'network' })
      },
    )
    return () => controller.abort()
  }, [attempt])

  const retry = useCallback(() => {
    setState({ status: 'loading' })
    setAttempt((n) => n + 1)
  }, [])
  return [state, retry]
}
