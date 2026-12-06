import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useAction } from './action'
import { admin, type TicketBoard } from './api'
import { ActionStatus } from './Panel'

// The tavern's lucky tickets (docs/tavern.md): the admin opens and closes
// the sale, and reads the urn — every number with its holder — for the
// draw, which happens off the site.
export function TavernAdmin({ board, reload }: { board: TicketBoard; reload: () => Promise<void> }) {
  const { t } = useTranslation('admin')
  const id = useId()
  const [asking, setAsking] = useState(false)
  const [action, run] = useAction()
  const next = !board.open

  const flip = () =>
    run(
      'sale',
      async () => {
        const result = await admin.setTicketSale(next)
        await reload()
        return result
      },
      (result) => (next ? t('tavern.opened', { count: result.pending }) : t('tavern.closed')),
    )

  return (
    <div className="panel-stack">
      <section className="queue-group" aria-labelledby={`${id}sale`}>
        <h2 className="queue-group__title" id={`${id}sale`}>
          {t('tavern.title')}{' '}
          <span className={`chip ${board.open ? 'chip--success' : ''}`}>{t(board.open ? 'tavern.state.open' : 'tavern.state.closed')}</span>
        </h2>
        <p className="text-muted">{t('tavern.lead')}</p>
        {asking && (
          <p className="request__title" id={`${id}question`}>
            {t(next ? 'tavern.confirmOpen' : 'tavern.confirmClose')}
          </p>
        )}
        <div className="panel-actions">
          {asking ? (
            <>
              <button
                className={`btn btn--sm ${next ? 'btn--primary' : 'btn--danger'}`}
                type="button"
                aria-describedby={`${id}question`}
                disabled={action.busy !== null}
                onClick={() => {
                  setAsking(false)
                  void flip()
                }}
              >
                {t(next ? 'tavern.open' : 'tavern.close')}
              </button>
              <button className="btn btn--ghost btn--sm" type="button" onClick={() => setAsking(false)}>
                {t('cancel')}
              </button>
            </>
          ) : (
            <button className={`btn btn--sm ${next ? 'btn--primary' : 'btn--ghost'}`} type="button" disabled={action.busy !== null} onClick={() => setAsking(true)}>
              {t(next ? 'tavern.open' : 'tavern.close')}
            </button>
          )}
        </div>
        <ActionStatus action={action} />
      </section>

      <section className="queue-group" aria-labelledby={`${id}urn`}>
        <h2 className="queue-group__title" id={`${id}urn`}>
          {t('tavern.urn')} <span className="chip">{board.tickets.length}</span>
        </h2>
        {board.tickets.length === 0 ? (
          <p className="text-muted">{t('tavern.empty')}</p>
        ) : (
          <table className="table">
            <caption className="sr-only">{t('tavern.urn')}</caption>
            <thead>
              <tr>
                <th scope="col">{t('tavern.number')}</th>
                <th scope="col" className="table__start">
                  {t('tavern.holder')}
                </th>
                <th scope="col">{t('tavern.kind')}</th>
              </tr>
            </thead>
            <tbody>
              {board.tickets.map((ticket) => (
                <tr key={ticket.number}>
                  <td>{ticket.number}</td>
                  <th scope="row">{ticket.nickname}</th>
                  <td>{t(ticket.guaranteed ? 'tavern.guaranteed' : 'tavern.bought')}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
    </div>
  )
}
