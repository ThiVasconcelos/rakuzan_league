import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { hideOnError } from '../art'
import { Icon } from '../components/Icon'
import { TeamTag } from '../components/TeamTag'
import { formatNumber } from '../format'
import { GAMES_PATH, PLAYERS_PATH } from '../routes'
import { type LeagueRecord, type PlayerRecord, type RecordKey, useLeagueRecords, usePlayerRecords } from './api'
import { championIcon } from './card'
import { ErrorState } from './ErrorState'

// Records (docs/players.md, Stats views — item 2; design-manual →
// Records): a player's best ranked games on the player page, and the
// league's championship records on the players page's Recordes tab.
// Positive records only; a value never says good or bad by color.

const formatRecord = (key: RecordKey, value: number, lng: string) =>
  formatNumber(value, lng, { maximumFractionDigits: key === 'csPerMin' ? 1 : 0 })

// The player page's block: one row per record, the game it was set in.
export function PlayerRecordsBlock({ id, linked }: { id: number; linked: boolean }) {
  const { t, i18n } = useTranslation('players')
  const lng = i18n.language
  const [state, retry] = usePlayerRecords(id)
  const day = (iso: string) => new Intl.DateTimeFormat(lng, { dateStyle: 'medium' }).format(new Date(iso))
  const game = (r: PlayerRecord) =>
    r.key === 'pentakills'
      ? t('records.lastOf', { champion: r.game.champion.name, when: day(r.game.playedAt) })
      : t('records.game', { champion: r.game.champion.name, queue: t(`queue.${r.game.queue}`), when: day(r.game.playedAt) })

  let body
  if (state.status === 'loading')
    body = (
      <p className="records__note" role="status">
        {t('state.loading', { ns: 'translation' })}
      </p>
    )
  else if (state.status === 'error') body = <ErrorState code={state.code} retry={retry} />
  else if (state.value.records.length === 0) body = <p className="records__note">{linked ? t('records.none') : t('records.noAccount')}</p>
  else
    body = (
      <>
        <p className="records__note">{t('records.since', { count: state.value.games, from: day(state.value.since) })}</p>
        <dl className="records">
          {state.value.records.map((r) => (
            <div key={r.key} className="records__row">
              <dt>{t(`records.key.${r.key}`)}</dt>
              <dd>
                <span className="records__value">{formatRecord(r.key, r.value, lng)}</span>
                <span className="records__game">
                  {game(r)}
                  {r.key !== 'pentakills' && (
                    <>
                      {' · '}
                      <span className={r.game.win ? 'chip chip--success' : 'chip'}>
                        <Icon name={r.game.win ? 'check' : 'cross'} />
                        {t(r.game.win ? 'games.win' : 'games.loss')}
                      </span>
                    </>
                  )}
                </span>
              </dd>
            </div>
          ))}
        </dl>
      </>
    )

  return (
    <section className="player-details__block" aria-labelledby="details-records">
      <h2 className="player-details__title" id="details-records">
        {t('records.title')}
      </h2>
      {body}
    </section>
  )
}

// The players page's Recordes tab: the league's championship records as a
// table — the record, its value, who set it (a link to the player), on
// which champion, in which game (a link to the game page) and when.
export function LeagueRecordsTab() {
  const { t, i18n } = useTranslation(['players', 'translation'])
  const lng = i18n.language
  const [state, retry] = useLeagueRecords()
  const day = (iso: string) => new Intl.DateTimeFormat(lng, { dateStyle: 'medium' }).format(new Date(iso))

  if (state.status === 'loading')
    return (
      <p className="players-empty" role="status">
        {t('state.loading', { ns: 'translation' })}
      </p>
    )
  if (state.status === 'error') return <ErrorState code={state.code} retry={retry} />
  const records: LeagueRecord[] = state.value.records
  return (
    <section className="league-records" aria-labelledby="league-records">
      <h2 className="t-title" id="league-records">
        {t('records.league.title')}
      </h2>
      <p className="records__note">{t('records.league.sub')}</p>
      {records.length === 0 ? (
        <p className="players-empty">{t('records.league.empty')}</p>
      ) : (
        <div className="table-scroll" role="region" aria-label={t('records.league.title')} tabIndex={0}>
          <table className="table league-records__table">
            <caption className="sr-only">{t('records.league.title')}</caption>
            <thead>
              <tr>
                <th scope="col">{t('records.league.record')}</th>
                <th scope="col">{t('records.league.value')}</th>
                <th scope="col">{t('records.league.player')}</th>
                <th scope="col">{t('records.league.champion')}</th>
                <th scope="col">{t('records.league.game')}</th>
                <th scope="col">{t('records.league.when')}</th>
              </tr>
            </thead>
            <tbody>
              {records.map((r) => (
                <tr key={r.key}>
                  <th scope="row">{t(`records.key.${r.key}`)}</th>
                  <td className="records__value">{formatRecord(r.key, r.value, lng)}</td>
                  <td>
                    <span className="league-records__who">
                      <TeamTag team={r.team} />
                      <Link className="text-link" to={`${PLAYERS_PATH}/${r.player.id}-${r.player.slug}`}>
                        {r.player.nickname}
                      </Link>
                    </span>
                  </td>
                  <td>
                    <span className="league-records__champ">
                      <span className="champ-row__icon" aria-hidden="true">
                        <span>{r.champion.name.slice(0, 2)}</span>
                        <img src={championIcon(r.champion.id)} alt="" loading="lazy" onError={hideOnError} />
                      </span>
                      {r.champion.name}
                    </span>
                  </td>
                  <td>
                    <Link className="text-link" to={`${GAMES_PATH}/${r.series.id}?jogo=${r.series.game}`}>
                      {t('records.league.versus', { team: r.series.opponent.tag, game: r.series.game })}
                    </Link>
                  </td>
                  <td>{day(r.playedAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
