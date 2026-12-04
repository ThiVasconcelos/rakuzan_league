import { useCallback, useEffect, useState } from 'react'

// Shape of GET /api/me — mirrors internal/api/auth.go.

export type Role = 'admin'

export interface Me {
  user: { id: number; discordId: string; name: string; avatarUrl: string }
  roles: Role[]
}

export type MeState =
  | { status: 'loading' }
  | { status: 'signedOut' }
  | { status: 'signedIn'; me: Me }
  // Sign-in is off on the server, or the API did not answer: no sign-in control.
  | { status: 'unavailable' }

// A full-page navigation: the server redirects to Discord, and Discord back to the site.
export const SIGN_IN_URL = '/api/auth/discord/login'

async function fetchMe(signal: AbortSignal): Promise<MeState> {
  const res = await fetch('/api/me', { signal })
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

// The signed-in user, and a sign-out that resolves false when it failed.
export function useMe(): [MeState, () => Promise<boolean>] {
  const [state, setState] = useState<MeState>({ status: 'loading' })

  useEffect(() => {
    const controller = new AbortController()
    fetchMe(controller.signal).then(setState, () => {
      if (!controller.signal.aborted) setState({ status: 'unavailable' })
    })
    return () => controller.abort()
  }, [])

  const signOut = useCallback(async () => {
    const ok = await postLogout()
    if (ok) setState({ status: 'signedOut' })
    return ok
  }, [])
  return [state, signOut]
}
