import { useCallback, useEffect, useState } from 'react'
import { refreshMe } from './auth/useMe'

// Shape of GET /api/season — mirrors internal/api/season_view.go.

export type StageKind = 'round' | 'semifinal' | 'final'
export type Position = 'top' | 'jungle' | 'mid' | 'bot' | 'support' | 'substitute'
// Positions in roster order (internal/league: Positions).
export const POSITIONS = ['top', 'jungle', 'mid', 'bot', 'support', 'substitute'] as const satisfies readonly Position[]
export type Qualification = 'final' | 'semifinal' | 'eliminated' | 'withdrawn'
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
  teams: Team[] // in standings order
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
  logoUrl: string | null // the team's image (design-manual → Team logo); null: none, the tag shows the letters
  withdrawn: boolean // removed during the season: its results stand, it plays no more (docs/league_rules.md, Managing teams)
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
  games: number // championship games entered: the game page (/jogos/{id}) has something to show
}

// Error codes the API returns, plus "network" for failed requests.
export type ErrorCode = 'season_not_found' | 'internal' | 'network'

const KNOWN_CODES: ErrorCode[] = ['season_not_found', 'internal', 'network']

// An API refusal by its stable code (docs/auth.md), or 'network' when no
// answer came. player: the team application's player it is about.
export class ApiError<C extends string = string> extends Error {
  readonly code: C
  readonly player?: number
  constructor(code: C, player?: number) {
    super(code)
    this.code = code
    this.player = player
  }
}

// The server's clock minus this device's, from the last answer's Date
// header: a deadline the server set counts down right on a skewed device.
let clockSkew = 0
export const serverNow = () => Date.now() + clockSkew

// The calls of one area, which explains the codes it lists: any other
// refusal is 'internal'. Every state-changing request is JSON but a Blob
// body, sent as it is under its own type — a team image (docs/auth.md); a
// session that ended meanwhile signs the page out.
export function apiClient<C extends string>(codes: readonly C[]) {
  type Code = C | 'internal' | 'network'

  async function call<T>(method: string, url: string, body?: unknown): Promise<T> {
    let res: Response
    try {
      const blob = body instanceof Blob
      res = await fetch(url, {
        method,
        headers: method === 'GET' ? undefined : { 'Content-Type': blob ? body.type : 'application/json' },
        body: body === undefined ? undefined : blob ? body : JSON.stringify(body),
      })
    } catch {
      throw new ApiError<Code>('network')
    }
    const date = Date.parse(res.headers.get('Date') ?? '')
    if (!Number.isNaN(date)) clockSkew = date - Date.now()
    if (res.status === 204) return undefined as T
    if (res.ok) return res.json()
    const answer: { error?: string; player?: number } = await res.json().catch(() => ({}))
    if (answer.error === 'unauthorized') void refreshMe()
    throw new ApiError<Code>(codes.find((c) => c === answer.error) ?? 'internal', answer.player)
  }

  // How a call failed; anything else thrown counts as 'network'.
  const errorOf = (err: unknown): ApiError<Code> => (err instanceof ApiError ? err : new ApiError<Code>('network'))

  return { call, errorOf }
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
