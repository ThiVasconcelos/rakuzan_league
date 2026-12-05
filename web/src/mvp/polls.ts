import { useEffect, useSyncExternalStore } from 'react'
import { apiClient, type Position, serverNow } from '../api'
import { useMe } from '../auth/useMe'

// Shapes of the MVP API — mirror internal/mvp (Poll, PollDetail) and
// docs/league_rules.md (MVP).

export type Scope = 'series' | 'round' | 'season'

export interface Candidate {
  playerId: number
  nickname: string
  slug: string
  teamId: number
  position?: Position
  votes?: number // closed polls only
}

export interface Poll {
  id: number
  scope: Scope
  stageId?: number // the round, or the series' stage
  seriesId?: number // series scope only
  teamIds: number[]
  openedAt: string
  closesAt: string
  closed: boolean
  myVote?: number // the viewer's candidate
  result: { votes: number; winners: Candidate[] } | null // once closed
}

export interface PollDetail extends Poll {
  candidates: Candidate[]
}

const CODES = ['poll_not_found', 'poll_closed', 'not_a_candidate', 'unauthorized'] as const
export type ErrorCode = (typeof CODES)[number] | 'internal' | 'network'

const { call, errorOf } = apiClient(CODES)
export { errorOf }

export const fetchPoll = (id: number) => call<PollDetail>('GET', `/api/mvp/polls/${id}`)

// Records the vote, replacing the viewer's earlier one, and brings the
// strips up to date with it.
export async function vote(pollId: number, playerId: number): Promise<PollDetail> {
  const poll = await call<PollDetail>('POST', `/api/mvp/polls/${pollId}/vote`, { playerId })
  publish(polls.map((p) => (p.id === poll.id ? poll : p)))
  return poll
}

// The season's polls, shared by every strip: read when the page that shows
// them opens, again when the viewer changes (their votes differ) and when
// an open poll closes (its result comes out). Until they load, or if they
// fail, the strips stay hidden: the season shows without them.
let polls: Poll[] = []
let latest = 0 // the newest read; an older answer is dropped
let viewer: number | undefined // the user the polls were read for
let unwatch: (() => void) | undefined
const CLOSE_MARGIN_MS = 2000
const listeners = new Set<() => void>()

function publish(next: Poll[]) {
  polls = next
  for (const listener of listeners) listener()
}

// On each tick of the clock: an open poll past its close (a little late, as
// the server's clock is only known to the second) has its result read. A
// failed read, or a device asleep through the close, only waits for the
// next tick.
function readClosed() {
  if (polls.some((p) => !p.closed && Date.parse(p.closesAt) + CLOSE_MARGIN_MS <= now)) void reloadPolls()
}

// Reads the polls; the strips show the newest answer.
export async function reloadPolls() {
  const request = ++latest
  try {
    const body = await call<{ polls: Poll[] }>('GET', '/api/mvp/polls')
    if (request === latest) publish(body.polls)
  } catch {
    // Without polls there is nothing to vote on; the next read may work.
  }
}

// Reads again when a different user is signed in (or none) than the one
// the polls were read for. The first answer about the session only notes
// it: the first read already carried the session cookie.
function seeViewer(user: number) {
  if (viewer !== undefined && viewer !== user) void reloadPolls()
  viewer = user
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  if (listeners.size === 1) {
    void reloadPolls()
    unwatch = subscribeClock(readClosed)
  }
  return () => {
    listeners.delete(listener)
    if (listeners.size === 0) unwatch?.()
  }
}

const snapshot = () => polls

export function usePolls(): Poll[] {
  const [me] = useMe()
  const user = me.status === 'signedIn' ? me.me.user.id : me.status === 'loading' ? undefined : 0
  useEffect(() => {
    if (user !== undefined) seeViewer(user)
  }, [user])
  return useSyncExternalStore(subscribe, snapshot)
}

// The server's clock, in steps fine enough for a countdown in minutes. One
// timer for every countdown on the page, and for the polls' closing.
const TICK_MS = 15_000
let now = serverNow()
let ticking: number | undefined
const clockListeners = new Set<() => void>()

function subscribeClock(listener: () => void) {
  clockListeners.add(listener)
  if (ticking === undefined) {
    now = serverNow()
    ticking = window.setInterval(() => {
      now = serverNow()
      for (const l of clockListeners) l()
    }, TICK_MS)
  }
  return () => {
    clockListeners.delete(listener)
    if (clockListeners.size > 0) return
    window.clearInterval(ticking)
    ticking = undefined
  }
}

export const useNow = () => useSyncExternalStore(subscribeClock, () => now)
