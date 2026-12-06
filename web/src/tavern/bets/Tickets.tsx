import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { formatNumber } from '../../format'
import { buyTickets, pickFreeTicket, type Table } from './api'
import { type Write, WriteStatus } from './WriteStatus'

// Lucky tickets (docs/tavern.md): numbers only, never a prize. While the
// sale is open the player buys some; their numbers are listed always.
export function Tickets({ table, write }: { table: Table; write: Write }) {
  const { t, i18n } = useTranslation('tavern')
  const n = (value: number) => formatNumber(value, i18n.language)
  const { tickets, rules, wallet } = table
  const [count, setCount] = useState(1)
  const [pick, setPick] = useState('')
  const countId = useId()
  const pickId = useId()
  const picked = Number(pick)
  const pickOk = Number.isInteger(picked) && picked >= rules.ticket.numberFrom && picked <= rules.ticket.numberTo
  const max = Math.max(1, Math.min(rules.ticket.maxPerBuy, Math.floor(wallet.balance / rules.ticket.price)))
  const cost = count * rules.ticket.price
  const canBuy = tickets.saleOpen && count >= 1 && count <= max && cost <= wallet.balance && write.busy === null

  return (
    <section className="bet-screen__section bet-tickets" aria-labelledby="bet-tickets-title">
      <h3 id="bet-tickets-title" className="bet-screen__title">
        {t('tickets.title')}
      </h3>
      <p className="bet-screen__aside">{t('tickets.lead')}</p>
      <p>{tickets.saleOpen ? t('tickets.open', { price: n(rules.ticket.price) }) : t('tickets.closed', { price: n(rules.ticket.price) })}</p>
      <p className="bet-screen__aside">{t('tickets.guaranteed')}</p>

      {tickets.freeToPick && (
        <form
          className="bet-tickets__buy bet-tickets__pick"
          aria-labelledby="bet-tickets-pick-title"
          onSubmit={(event) => {
            event.preventDefault()
            write.run('pick', () => pickFreeTicket(picked), () => t('tickets.pick.done', { n: picked }))
          }}
        >
          <h4 id="bet-tickets-pick-title" className="bet-screen__title">
            {t('tickets.pick.title')}
          </h4>
          <p className="bet-screen__aside">{t('tickets.pick.lead', { from: rules.ticket.numberFrom, to: rules.ticket.numberTo })}</p>
          <div className="field">
            <label className="field__label" htmlFor={pickId}>
              {t('tickets.pick.number')}
            </label>
            <input
              id={pickId}
              className="input"
              type="number"
              inputMode="numeric"
              min={rules.ticket.numberFrom}
              max={rules.ticket.numberTo}
              required
              value={pick}
              onChange={(event) => setPick(event.target.value)}
            />
          </div>
          <button className="btn btn--primary btn--sm" type="submit" disabled={!pickOk || write.busy !== null} aria-busy={write.busy === 'pick' || undefined}>
            {t('tickets.pick.take')}
          </button>
        </form>
      )}
      {/* The pick's outcome outlives its form: a picked ticket closes it. */}
      <WriteStatus write={write} name="pick" />

      {tickets.saleOpen && (
        <form
          className="bet-tickets__buy"
          onSubmit={(event) => {
            event.preventDefault()
            write.run('tickets', () => buyTickets(count), () => t('tickets.bought', { count }))
          }}
        >
          <div className="field">
            <label className="field__label" htmlFor={countId}>
              {t('tickets.count')}
            </label>
            <input
              id={countId}
              className="input"
              type="number"
              inputMode="numeric"
              min={1}
              max={max}
              value={count}
              onChange={(event) => setCount(Math.max(1, Math.min(max, Number(event.target.value) || 1)))}
            />
            <p className="field__hint">{t('tickets.cost', { count: cost, n: n(cost) })}</p>
          </div>
          <button className="btn btn--primary btn--sm" type="submit" disabled={!canBuy} aria-busy={write.busy === 'tickets' || undefined}>
            {t('tickets.buy')}
          </button>
          <WriteStatus write={write} name="tickets" />
        </form>
      )}

      <h4 className="bet-screen__title">{t('tickets.mine')}</h4>
      {tickets.mine.length === 0 ? (
        <p className="bet-screen__empty">{t('tickets.none')}</p>
      ) : (
        <ul className="bet-tickets__list">
          {tickets.mine.map((ticket) => (
            <li key={ticket.number} className="bet-tickets__number">
              <span>{ticket.number}</span>
              {ticket.guaranteed && <span className="chip chip--success">{t('tickets.free')}</span>}
            </li>
          ))}
        </ul>
      )}
      <p className="bet-screen__aside">{t('tickets.total', { count: tickets.sold, sold: n(tickets.sold), holders: n(tickets.holders) })}</p>
    </section>
  )
}
