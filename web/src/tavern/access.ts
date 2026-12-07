import { useCallback, useState } from 'react'
import { refreshMe, useMe } from '../auth/useMe'
import { requestSeat, type TavernAccess } from './bets/api'

// The tavern's access (docs/tavern.md, Access): the season's mode and the
// viewer's seat, from /api/me, plus the request for a guest seat. The
// tavern's gate and the arena's lobby both read it.
export function useTavernSeat(): { access: TavernAccess | null; busy: boolean; failed: boolean; request: () => Promise<void> } {
  const [me] = useMe()
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const access = me.status === 'signedIn' ? me.me.tavern : null
  const request = useCallback(async () => {
    setBusy(true)
    setFailed(false)
    try {
      await requestSeat()
      await refreshMe()
    } catch {
      setFailed(true)
    } finally {
      setBusy(false)
    }
  }, [])
  return { access, busy, failed, request }
}
