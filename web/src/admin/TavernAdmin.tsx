import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useAction } from './action'
import { admin, type TavernAccessBoard, type TavernGuest, type TavernMode, type TicketBoard } from './api'
import { ActionStatus } from './Panel'

// The tavern's lucky tickets (docs/tavern.md): the admin opens and closes
// the sale, and reads the urn — every number with its holder — for the
// draw, which happens off the site.
const MODES = ['closed', 'approval', 'open'] as const

interface Props {
  board: TicketBoard
  reload: () => Promise<void>
  access: TavernAccessBoard
  reloadAccess: () => Promise<void>
  root: boolean // only a root admin changes the mode
}

export function TavernAdmin({ board, reload, access, reloadAccess, root }: Props) {
  const { t } = useTranslation('admin')
  const id = useId()
  const [asking, setAsking] = useState(false)
  const [action, run] = useAction()
  const [gate, runGate] = useAction()
  const next = !board.open

  const setMode = (mode: TavernMode) =>
    runGate(
      `mode-${mode}`,
      async () => {
        await admin.setTavernAccess(mode)
        await reloadAccess()
      },
      t(`tavern.access.set.${mode}`),
    )
  const decide = (guest: TavernGuest, approved: boolean) =>
    runGate(
      `guest-${guest.playerId}`,
      async () => {
        await admin.decideGuest(guest.playerId, approved)
        await reloadAccess()
      },
      t(approved ? 'tavern.access.approved' : 'tavern.access.rejected', { name: guest.nickname }),
    )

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
      <section className="queue-group" aria-labelledby={`${id}access`}>
        <h2 className="queue-group__title" id={`${id}access`}>
          {t('tavern.access.title')}{' '}
          <span className={`chip ${access.mode === 'open' ? 'chip--success' : access.mode === 'approval' ? 'chip--warning' : ''}`}>
            {t(`tavern.access.mode.${access.mode}`)}
          </span>
        </h2>
        <p className="text-muted">{t('tavern.access.lead')}</p>
        <div className="segmented" role="group" aria-label={t('tavern.access.title')}>
          {MODES.map((mode) => (
            <button
              key={mode}
              type="button"
              className="segmented__option"
              aria-pressed={access.mode === mode}
              disabled={!root || gate.busy !== null || access.mode === mode}
              title={root ? undefined : t('tavern.access.rootOnly')}
              onClick={() => void setMode(mode)}
            >
              {t(`tavern.access.mode.${mode}`)}
            </button>
          ))}
        </div>
        <p className="text-muted">{t(`tavern.access.hint.${access.mode}`)}</p>
        {!root && <p className="text-muted">{t('tavern.access.rootOnly')}</p>}
        <h3 className="request__title">
          {t('tavern.access.guests')} <span className="chip">{access.guests.length}</span>
        </h3>
        {access.guests.length === 0 ? (
          <p className="text-muted">{t('tavern.access.noGuests')}</p>
        ) : (
          <table className="table">
            <caption className="sr-only">{t('tavern.access.guests')}</caption>
            <thead>
              <tr>
                <th scope="col" className="table__start">
                  {t('tavern.access.guest')}
                </th>
                <th scope="col">{t('tavern.access.status')}</th>
                <th scope="col">{t('tavern.access.decide')}</th>
              </tr>
            </thead>
            <tbody>
              {access.guests.map((guest) => (
                <tr key={guest.playerId}>
                  <th scope="row">
                    {guest.nickname} <span className="text-muted">({guest.name})</span>
                  </th>
                  <td>
                    <span className={`chip ${guest.status === 'approved' ? 'chip--success' : guest.status === 'pending' ? 'chip--warning' : ''}`}>
                      {t(`tavern.access.statuses.${guest.status}`)}
                    </span>
                  </td>
                  <td>
                    <div className="panel-actions">
                      {guest.status !== 'approved' && (
                        <button className="btn btn--primary btn--sm" type="button" disabled={gate.busy !== null} onClick={() => void decide(guest, true)}>
                          {t('decide.approve')}
                        </button>
                      )}
                      {guest.status !== 'rejected' && (
                        <button className="btn btn--ghost btn--sm" type="button" disabled={gate.busy !== null} onClick={() => void decide(guest, false)}>
                          {t('decide.reject')}
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <ActionStatus action={gate} />
      </section>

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
