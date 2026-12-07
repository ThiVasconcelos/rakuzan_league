import { useTranslation } from 'react-i18next'
import { useMe } from '../../auth/useMe'
import { Icon } from '../../components/Icon'
import { formatNumber } from '../../format'
import type { Table } from './api'

// The alley's rich: this season's balances and lucky tickets, richest
// total first (a ticket counts at its price), with the pot the final's
// winners will share. Ten rows tall, then it scrolls inside.
export function Leaderboard({ table }: { table: Table }) {
  const { t, i18n } = useTranslation('tavern')
  const [me] = useMe()
  const mine = me.status === 'signedIn' ? me.me.player?.id : undefined
  const n = (value: number) => formatNumber(value, i18n.language)
  return (
    <section className="bet-screen__section" aria-labelledby="bet-rich-title">
      <h3 id="bet-rich-title" className="sr-only">
        {t('rich.title')}
      </h3>
      <div className="bet-rich__scroll">
      <table className="table bet-rich">
        <caption className="sr-only">{t('rich.caption')}</caption>
        <thead>
          <tr>
            <th scope="col" className="bet-rich__rank">
              <abbr title={t('rich.rankLong')}>{t('rich.rank')}</abbr>
            </th>
            <th scope="col" className="table__start">
              {t('rich.player')}
            </th>
            <th scope="col" className="bet-rich__num">
              {t('rich.balance')}
            </th>
            <th scope="col" className="bet-rich__num">
              {t('rich.tickets')}
            </th>
            <th scope="col" className="bet-rich__balance">
              {t('rich.total')}
            </th>
          </tr>
        </thead>
        <tbody>
          {table.leaderboard.map((row) => {
            // Ties share a rank: 1, 1, 3. The baron is the richest alone.
            const rank = table.leaderboard.findIndex((other) => other.total === row.total) + 1
            const baron = rank === 1 && row.total > 0 && table.leaderboard.filter((other) => other.total === row.total).length === 1
            return (
              <tr key={row.playerId} className={row.playerId === mine ? 'bet-rich__me' : undefined}>
                <td className="bet-rich__rank">{n(rank)}</td>
                <th scope="row">
                  <span className="bet-rich__name">
                    {row.nickname}
                    {baron && (
                      <span className="chip chip--gold">
                        <Icon name="flag" />
                        {t('rich.baron')}
                      </span>
                    )}
                    {row.playerId === mine && <span className="chip chip--accent">{t('rich.you')}</span>}
                    {row.balance === 0 && <span className="chip chip--warning">{t('wallet.broke')}</span>}
                  </span>
                </th>
                <td className="bet-rich__num">{n(row.balance)}</td>
                <td className="bet-rich__num">{n(row.tickets)}</td>
                <td className="bet-rich__balance">{n(row.total)}</td>
              </tr>
            )
          })}
        </tbody>
      </table>
      </div>
      <p className="bet-screen__aside">{t('rich.ticketWorth', { n: n(table.rules.ticket.price) })}</p>
      <p className="bet-screen__aside">{t('rich.pot', { count: table.pot, n: n(table.pot) })}</p>
    </section>
  )
}
