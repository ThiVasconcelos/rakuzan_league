import { useCallback, useSyncExternalStore } from 'react'

// Shape of GET /api/me — mirrors internal/api/auth.go.

export type Role = 'admin' | 'root' // root: from ADMIN_DISCORD_IDS, the league's owner

export interface Me {
  user: { id: number; discordId: string; name: string; avatarUrl: string }
  roles: Role[]
  // The player the user is linked to (a claim or a free agent approval).
  player: { id: number; slug: string; nickname: string; riotId: string | null } | null
  presides: number | null // the team the user presides: the president panel
  settings: { sharesTeammates: boolean } | null // the linked player's choices (PUT /api/me/settings)
  // The tavern's access mode this season and the viewer's seat
  // (docs/tavern.md, Access): player (linked), guest, pending, rejected, none.
  tavern: { mode: 'closed' | 'approval' | 'open'; status: 'player' | 'guest' | 'pending' | 'rejected' | 'none' }
}

export type MeState =
  | { status: 'loading' }
  | { status: 'signedOut' }
  | { status: 'signedIn'; me: Me }
  // Sign-in is off on the server, or the API did not answer: no sign-in control.
  | { status: 'unavailable' }

// A full-page navigation: the server redirects to Discord, and Discord back to the site.
export const SIGN_IN_URL = '/api/auth/discord/login'

async function fetchMe(): Promise<MeState> {
  const res = await fetch('/api/me')
  if (res.ok) return { status: 'signedIn', me: await res.json() }
  const body: { error?: string } = await res.json().catch(() => ({}))
  // 401 auth_disabled means sign-in is off.
  return body.error === 'unauthorized' ? { status: 'signedOut' } : { status: 'unavailable' }
}

// Ends the session. The JSON content type is required on every state-changing
// request (docs/auth.md).
async function postLogout(): Promise<boolean> {
  try {
    const res = await fetch('/api/auth/logout', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
    })
    return res.ok
  } catch {
    return false
  }
}

// One answer per visit, shared by every component that asks: the nav's
// account control and the pages that depend on who is signed in.
let state: MeState = { status: 'loading' }
let requested = false
let latest = 0 // the newest request; an older answer is dropped
const listeners = new Set<() => void>()

function publish(next: MeState) {
  state = next
  for (const listener of listeners) listener()
}

// Asks the server again — after something changed the user's account, such
// as a claim that linked a player, or an API call that found the session gone.
export async function refreshMe(): Promise<void> {
  requested = true
  const request = ++latest
  let next: MeState
  try {
    next = await fetchMe()
  } catch {
    next = { status: 'unavailable' }
  }
  if (request === latest) publish(next)
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  if (!requested) void refreshMe()
  return () => {
    listeners.delete(listener)
  }
}

const snapshot = () => state

// The signed-in user, and a sign-out that resolves false when it failed.
export function useMe(): [MeState, () => Promise<boolean>] {
  const current = useSyncExternalStore(subscribe, snapshot)
  const signOut = useCallback(async () => {
    const ok = await postLogout()
    if (ok) {
      latest++ // a request still on its way predates the sign-out
      publish({ status: 'signedOut' })
    }
    return ok
  }, [])
  return [current, signOut]
}

// Discord always sends the user back to the home page; the page they signed
// in from waits in this tab's storage for as long as the sign-in may take.
const RETURN_KEY = 'signInReturn'
const RETURN_TTL_MS = 10 * 60_000 // the server's OAuth state cookie lasts as long

// Call when a sign-in link is followed: the current page is where to return.
export function rememberSignInPage() {
  const { pathname, search, hash } = window.location
  try {
    sessionStorage.setItem(RETURN_KEY, JSON.stringify({ path: pathname + search + hash, at: Date.now() }))
  } catch {
    // Storage can be blocked; the user lands on the home page instead.
  }
}

// The page to return to after signing in, once: reading it forgets it.
export function takeSignInPage(): string | null {
  try {
    const saved = sessionStorage.getItem(RETURN_KEY)
    sessionStorage.removeItem(RETURN_KEY)
    if (!saved) return null
    const { path, at }: { path?: unknown; at?: unknown } = JSON.parse(saved)
    const fresh = typeof at === 'number' && Date.now() - at < RETURN_TTL_MS
    // Only a path on this site: never an address somewhere else.
    return fresh && typeof path === 'string' && path.startsWith('/') && !path.startsWith('//') ? path : null
  } catch {
    return null
  }
}
