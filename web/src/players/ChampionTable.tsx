import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, type To } from 'react-router'
import { hideOnError } from '../art'
import { Icon } from '../components/Icon'
import { formatNumber } from '../format'
import { type ChampionRow, type ChampionTable, type Unit, useChampionTable, type View } from './api'
import { championIcon, formatValue } from './card'
import { ErrorState } from './ErrorState'

// Rows shown before "show all".
const ROWS_SHOWN = 6

// The sortable columns after the champion, in order; each reads its value
// from a row (null: unknown, sorted last).
const COLUMNS = ['games', 'record', 'winRate', 'kda', 'csPerMin', 'damagePerMin', 'killParticipation', 'laningLead'] as const
type Column = 'champion' | (typeof COLUMNS)[number]
type Sort = { column: Column; descending: boolean }

const winRate = (r: ChampionRow) => (r.games > 0 ? (r.wins / r.games) * 100 : null)
const VALUE: Record<(typeof COLUMNS)[number], (r: ChampionRow) => number | null> = {
  games: (r) => r.games,
  record: (r) => r.wins,
  winRate,
  kda: (r) => r.kda,
  csPerMin: (r) => r.csPerMin,
  damagePerMin: (r) => r.damagePerMin,
  killParticipation: (r) => r.killParticipation,
  laningLead: (r) => r.laningLead,
}
const UNIT: Record<(typeof COLUMNS)[number], Unit> = {
  games: 'count',
  record: 'count',
  winRate: 'percent',
  kda: 'ratio',
  csPerMin: 'count',
  damagePerMin: 'count',
  killParticipation: 'percent',
  laningLead: 'percent',
}
// One number of decimals per column, so a column reads down.
const DIGITS: Partial<Record<(typeof COLUMNS)[number], number>> = { kda: 2, csPerMin: 1, damagePerMin: 0 }

function sorted(rows: ChampionRow[], { column, descending }: Sort): ChampionRow[] {
  const sign = descending ? -1 : 1
  return [...rows].sort((a, b) => {
    if (column === 'champion') return sign * a.name.localeCompare(b.name)
    const [x, y] = [VALUE[column](a), VALUE[column](b)]
    if (x === null || y === null) return x === y ? b.games - a.games : x === null ? 1 : -1
    return sign * (x - y) || b.games - a.games || a.name.localeCompare(b.name)
  })
}

interface Props {
  playerId: number
  view: View
  role: string // a lane, or "" for the main role
  title: string // the block's heading: which role and view
  link: (champion: string) => { to: To; state: unknown } // opens More details filtered to it
}

// The champion table (design-manual → Role views): every champion at the
// page's role and view, sortable; a champion the details filter offers
// links there.
export function ChampionTableBlock({ playerId, view, role, title, link }: Props) {
  const { t } = useTranslation('players')
  const [state, retry] = useChampionTable(playerId, view, role)
  const id = useId()
  let body
  if (state.status === 'loading') body = <div className="player-details__loading skeleton" aria-hidden="true" />
  else if (state.status === 'error') body = <ErrorState code={state.code} retry={retry} />
  else if (state.value.champions.length === 0) body = <p className="player-details__note">{t(`championTable.none.${view}`)}</p>
  else body = <Table key={`${view}:${role}`} table={state.value} caption={title} link={link} />
  return (
    <section className="player-details__block" aria-labelledby={id}>
      <h2 className="player-details__title" id={id}>
        {title}
      </h2>
      {body}
    </section>
  )
}

function Table({ table, caption, link }: { table: ChampionTable; caption: string; link: Props['link'] }) {
  const { t, i18n } = useTranslation('players')
  const [sort, setSort] = useState<Sort>({ column: 'games', descending: true })
  const [all, setAll] = useState(false)
  const lng = i18n.language
  const rows = sorted(table.champions, sort)
  const shown = all ? rows : rows.slice(0, ROWS_SHOWN)
  const show = (column: (typeof COLUMNS)[number], r: ChampionRow) => {
    if (column === 'record') return t('championTable.recordValue', { wins: r.wins, losses: r.games - r.wins })
    const v = VALUE[column](r)
    if (v === null) return t('stat.missing')
    if (column === 'games') return formatNumber(v, lng)
    const digits = DIGITS[column]
    const options = digits === undefined ? undefined : { minimumFractionDigits: digits, maximumFractionDigits: digits }
    return t(`unit.${UNIT[column]}`, { value: formatValue(v, UNIT[column], lng, options) })
  }
  const head = (column: Column) => {
    const active = sort.column === column
    // A first press sorts numbers high to low and names A to Z.
    const press = () => setSort({ column, descending: active ? !sort.descending : column !== 'champion' })
    return (
      <th key={column} scope="col" aria-sort={active ? (sort.descending ? 'descending' : 'ascending') : undefined}>
        <button type="button" className="sort-button" onClick={press}>
          {column === 'champion' ? (
            t('championTable.column.champion')
          ) : (
            <abbr title={t(`championTable.long.${column}`)}>{t(`championTable.column.${column}`)}</abbr>
          )}
          <Icon name="chevron-right" />
        </button>
      </th>
    )
  }
  return (
    <>
      <div className="table-scroll" role="region" aria-label={caption} tabIndex={0}>
        <table className="table champ-table">
          <caption className="sr-only">{t('championTable.caption', { title: caption })}</caption>
          <thead>
            <tr>
              {head('champion')}
              {COLUMNS.map(head)}
            </tr>
          </thead>
          <tbody>
            {shown.map((r) => {
              const champ = (
                <>
                  <span className="champ-row__icon" aria-hidden="true">
                    <span>{r.name.slice(0, 2)}</span>
                    <img src={championIcon(r.id)} alt="" loading="lazy" onError={hideOnError} />
                  </span>
                  <span className="champ-table__name">{r.name}</span>
                </>
              )
              const to = r.games >= table.minChampionGames ? link(r.id) : undefined
              return (
                <tr key={r.id}>
                  <th scope="row">
                    {to ? (
                      <Link className="champ-table__champ" to={to.to} state={to.state} aria-label={t('championTable.open', { champion: r.name })}>
                        {champ}
                      </Link>
                    ) : (
                      <span className="champ-table__champ">{champ}</span>
                    )}
                  </th>
                  {COLUMNS.map((column) => (
                    <td key={column}>{show(column, r)}</td>
                  ))}
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      {rows.length > ROWS_SHOWN && (
        <button type="button" className="btn btn--ghost btn--sm player-details__more" aria-expanded={all} onClick={() => setAll(!all)}>
          {all ? t('details.showFewer') : t('details.showAll', { total: rows.length })}
        </button>
      )}
    </>
  )
}
