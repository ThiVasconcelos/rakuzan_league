import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { hideOnError } from '../art'
import { formatNumber } from '../format'
import { type Matchup, useMatchups } from './api'
import { championIcon } from './card'
import { ErrorState } from './ErrorState'

// Ranked lane matchups by champion (docs/players.md, Stats views — item
// 12; design-manual → Role views): the champions faced in lane at the
// page's role, 5+ games each, most games first — never by win rate.
export function MatchupsBlock({ playerId, role, position }: { playerId: number; role: string; position: string }) {
  const { t, i18n } = useTranslation('players')
  const [state, retry] = useMatchups(playerId, role)
  const id = useId()
  const lng = i18n.language
  let body
  if (state.status === 'loading') body = <div className="player-details__loading skeleton" aria-hidden="true" />
  else if (state.status === 'error') body = <ErrorState code={state.code} retry={retry} />
  else if (state.value.matchups.length === 0)
    body = <p className="player-details__note">{t('matchups.none', { min: state.value.minGames, count: state.value.games })}</p>
  else {
    const { matchups, games, minGames } = state.value
    const rate = (m: Matchup) => formatNumber(m.wins / m.games, lng, { style: 'percent', maximumFractionDigits: 0 })
    body = (
      <>
        <p className="player-details__note">{t('matchups.note', { count: games, min: minGames })}</p>
        <div className="table-scroll" role="region" aria-label={t('matchups.title', { position })} tabIndex={0}>
          <table className="table matchups">
            <caption className="sr-only">{t('matchups.title', { position })}</caption>
            <thead>
              <tr>
                <th scope="col">{t('matchups.column.champion')}</th>
                <th scope="col">{t('matchups.column.games')}</th>
                <th scope="col">{t('matchups.column.record')}</th>
                <th scope="col">{t('matchups.column.rate')}</th>
              </tr>
            </thead>
            <tbody>
              {matchups.map((m) => (
                <tr key={m.champion.id}>
                  <th scope="row">
                    <span className="champ-table__champ">
                      <span className="champ-row__icon" aria-hidden="true">
                        <span>{m.champion.name.slice(0, 2)}</span>
                        <img src={championIcon(m.champion.id)} alt="" loading="lazy" onError={hideOnError} />
                      </span>
                      <span className="champ-table__name">{m.champion.name}</span>
                    </span>
                  </th>
                  <td>{formatNumber(m.games, lng)}</td>
                  <td>{t('matchups.recordValue', { wins: m.wins, losses: m.games - m.wins })}</td>
                  <td>{rate(m)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </>
    )
  }
  return (
    <section className="player-details__block" aria-labelledby={id}>
      <h2 className="player-details__title" id={id}>
        {t('matchups.title', { position })}
      </h2>
      {body}
    </section>
  )
}
