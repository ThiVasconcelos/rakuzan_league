import { useCallback, useState } from 'react'
import { codeOf, type ErrorCode } from './api'

// The outcome of the writes made from one place: which is running, and how
// the last one ended.
export interface Action {
  busy: string | null // the key of the write running
  done: string | null // what the last write did
  error: ErrorCode | null
}

const IDLE: Action = { busy: null, done: null, error: null }

// Runs a write under key; done says what it did, from its answer. run
// resolves whether the write went through.
export type Run = <T>(key: string, write: () => Promise<T>, done: string | ((answer: T) => string)) => Promise<boolean>

export function useAction(): [Action, Run] {
  const [action, setAction] = useState<Action>(IDLE)
  const run: Run = useCallback(async (key, write, done) => {
    setAction({ busy: key, done: null, error: null })
    try {
      const answer = await write()
      setAction({ busy: null, done: typeof done === 'string' ? done : done(answer), error: null })
      return true
    } catch (err) {
      setAction({ busy: null, done: null, error: codeOf(err) })
      return false
    }
  }, [])
  return [action, run]
}
