import { Icon } from '../../components/Icon'
import type { Table } from './api'

// The writes made from the bet screen: which one runs, and how the last
// one ended, by key. run shows the table the write answered with.
export interface Write {
  busy: string | null
  status: { key: string; ok: boolean; text: string } | null
  run: (key: string, write: () => Promise<Table>, done: (table: Table) => string) => void
}

// The last write made from one place (design-manual → Panels, Feedback),
// by its key or keys: a polite line when it went through, an alert when it
// did not.
export function WriteStatus({ write, name }: { write: Write; name: string | readonly string[] }) {
  const key = write.status?.key
  const status = key !== undefined && (typeof name === 'string' ? name === key : name.includes(key)) ? write.status : null
  if (status && !status.ok)
    return (
      <span className="panel-status panel-status--error bet-status" role="alert">
        <Icon name="alert" />
        {status.text}
      </span>
    )
  return (
    <span className="panel-status bet-status" role="status">
      {status && (
        <>
          <Icon name="check" />
          {status.text}
        </>
      )}
    </span>
  )
}
