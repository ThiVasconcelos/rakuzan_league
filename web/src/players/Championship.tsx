import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { hideOnError } from '../art'
import { formatNumber } from '../format'
import { type Lane, type MetaChampion, type RoleStats, useChampionshipStats } from './api'
import { championIcon } from './card'
import { ErrorState } from './ErrorState'
import { RoleIcon } from './RoleIcon'

type Order = 'games' | 'name'

// The players page's Campeonato tab (docs/players.md, Stats views — item
// 10; design-manual → Championship stats): the season's championship games
// by role, then the champion meta in a neutral order — by games or by name,
// never by win rate.
export function ChampionshipTab() {
  const { t, i18n } = useTranslation(['players', 'translation'])
  const [state, retry] = useChampionshipStats()
  const [order, setOrder] = useState<Order>('games')
  const lng = i18n.language

  if (state.status === 'loading')
    return (
      <p className="players-empty" role="status">
        {t('state.loading', { ns: 'translation' })}
      </p>
    )
  if (state.status === 'error') return <ErrorState code={state.code} retry={retry} />
  const { games, byRole, champions } = state.value
  if (games === 0) return <p className="players-empty">{t('championship.empty')}</p>

  const n = (v: number, digits = 0) => formatNumber(v, lng, { minimumFractionDigits: digits, maximumFractionDigits: digits })
  const percent = (v: number) => formatNumber(v, lng, { style: 'percent', maximumFractionDigits: 0 })
  const position = (p: Lane) => t(`position.${p}`, { ns: 'translation' })
  const roleRow = (r: RoleStats) => (
    <tr key={r.position}>
      <th scope="row">
        <span className="championship__role">
          <RoleIcon role={r.position} />
          {position(r.position)}
        </span>
      </th>
      <td>{n(r.lines)}</td>
      <td>{n(r.players)}</td>
      <td>{r.lines > 0 ? t('championship.kda', { kills: n(r.kills, 1), deaths: n(r.deaths, 1), assists: n(r.assists, 1) }) : t('stat.missing')}</td>
      <td>{r.lines > 0 ? n(r.csPerMin, 1) : t('stat.missing')}</td>
      <td>{r.lines > 0 ? n(r.damagePerMin) : t('stat.missing')}</td>
      <td>{r.lines > 0 ? n(r.goldPerMin) : t('stat.missing')}</td>
      <td>{r.lines > 0 ? n(r.visionPerMin, 2) : t('stat.missing')}</td>
      <td>{r.killParticipation === null ? t('stat.missing') : percent(r.killParticipation)}</td>
    </tr>
  )
  const sorted = order === 'games' ? champions : [...champions].sort((a, b) => a.champion.name.localeCompare(b.champion.name, lng))
  const champRow = (c: MetaChampion) => (
    <tr key={c.champion.id}>
      <th scope="row">
        <span className="champ-table__champ">
          <span className="champ-row__icon" aria-hidden="true">
            <span>{c.champion.name.slice(0, 2)}</span>
            <img src={championIcon(c.champion.id)} alt="" loading="lazy" onError={hideOnError} />
          </span>
          <span className="champ-table__name">{c.champion.name}</span>
        </span>
      </th>
      <td>{n(c.games)}</td>
      <td>{t('championship.recordValue', { wins: c.wins, losses: c.games - c.wins })}</td>
      <td>{percent(c.wins / c.games)}</td>
      <td>{n(c.players)}</td>
      <td>{c.positions.map((p) => t('championship.at', { position: position(p.position), count: p.games })).join(' · ')}</td>
    </tr>
  )

  return (
    <div className="championship">
      <section aria-labelledby="championship-roles">
        <h2 className="t-title" id="championship-roles">
          {t('championship.roles.title')}
        </h2>
        <p className="records__note">{t('championship.roles.sub', { count: games })}</p>
        <div className="table-scroll" role="region" aria-label={t('championship.roles.title')} tabIndex={0}>
          <table className="table championship__table">
            <caption className="sr-only">{t('championship.roles.title')}</caption>
            <thead>
              <tr>
                <th scope="col">{t('championship.roles.role')}</th>
                <th scope="col">{t('championship.roles.lines')}</th>
                <th scope="col">{t('championship.roles.players')}</th>
                <th scope="col">
                  <abbr title={t('championship.roles.kdaLong')}>{t('championship.roles.kdaShort')}</abbr>
                </th>
                <th scope="col">{t('championship.roles.csPerMin')}</th>
                <th scope="col">{t('championship.roles.damagePerMin')}</th>
                <th scope="col">{t('championship.roles.goldPerMin')}</th>
                <th scope="col">{t('championship.roles.visionPerMin')}</th>
                <th scope="col">
                  <abbr title={t('championship.roles.kpLong')}>{t('championship.roles.kpShort')}</abbr>
                </th>
              </tr>
            </thead>
            <tbody>{byRole.map(roleRow)}</tbody>
          </table>
        </div>
      </section>
      <section aria-labelledby="championship-meta">
        <div className="championship__head">
          <h2 className="t-title" id="championship-meta">
            {t('championship.meta.title')}
          </h2>
          <div className="segmented" role="group" aria-label={t('championship.meta.order')}>
            {(['games', 'name'] as const).map((o) => (
              <button key={o} type="button" className="segmented__option" aria-pressed={order === o} onClick={() => setOrder(o)}>
                {t(`championship.meta.by.${o}`)}
              </button>
            ))}
          </div>
        </div>
        <p className="records__note">{t('championship.meta.sub')}</p>
        <div className="table-scroll" role="region" aria-label={t('championship.meta.title')} tabIndex={0}>
          <table className="table championship__table">
            <caption className="sr-only">{t('championship.meta.title')}</caption>
            <thead>
              <tr>
                <th scope="col">{t('championship.meta.champion')}</th>
                <th scope="col">{t('championship.meta.games')}</th>
                <th scope="col">{t('championship.meta.record')}</th>
                <th scope="col">{t('championship.meta.rate')}</th>
                <th scope="col">{t('championship.meta.players')}</th>
                <th scope="col">{t('championship.meta.where')}</th>
              </tr>
            </thead>
            <tbody>{sorted.map(champRow)}</tbody>
          </table>
        </div>
      </section>
    </div>
  )
}
