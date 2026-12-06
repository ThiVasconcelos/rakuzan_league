import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { hideOnError } from '../art'
import { Icon } from '../components/Icon'
import { formatDateTime, formatNumber } from '../format'
import { GAMES_PATH } from '../routes'
import type { GameRow } from './api'
import { championIcon, formatValue } from './card'

// The latest games, newest first (design-manual → Details panel, Game
// list): one row per game, the same shape for ranked and championship
// games. Below md only champion, result, K/D/A and CS show; the rest from
// md. Dates in the season's time zone (the browser's until it loads).
// Never another participant's data or a Riot ID from a stored match.
export function GameList({ games, timeZone }: { games: GameRow[]; timeZone?: string }) {
  const { t, i18n } = useTranslation(['players', 'translation'])
  const lng = i18n.language
  const zone = timeZone ?? Intl.DateTimeFormat().resolvedOptions().timeZone
  const num = (v: number | null, options?: Intl.NumberFormatOptions) => (v === null ? t('stat.missing') : formatNumber(v, lng, options))
  const pct = (v: number | null) => (v === null ? t('stat.missing') : formatValue(v, 'percent', lng))
  const compact = { notation: 'compact', maximumFractionDigits: 1 } as const
  const signed = { ...compact, signDisplay: 'exceptZero' } as const

  return (
    <table className="table game-list">
      <caption className="sr-only">{t('games.caption')}</caption>
      <thead>
        <tr>
          <th scope="col">{t('games.game')}</th>
          <th scope="col">{t('games.result')}</th>
          <th scope="col">
            <abbr title={t('games.kdaLong')}>{t('games.kda')}</abbr>
          </th>
          <th scope="col">{t('games.cs')}</th>
          <th scope="col" className="hide-below-md">
            {t('games.gold')}
          </th>
          <th scope="col" className="hide-below-md">
            {t('games.damage')}
          </th>
          <th scope="col" className="hide-below-md">
            {t('games.vision')}
          </th>
          <th scope="col" className="hide-below-md">
            <abbr title={t('games.kpLong')}>{t('games.kp')}</abbr>
          </th>
          <th scope="col" className="hide-below-md">
            <abbr title={t('games.shareLong')}>{t('games.share')}</abbr>
          </th>
          <th scope="col" className="hide-below-md">
            <abbr title={t('games.csAt10Long')}>{t('games.csAt10')}</abbr>
          </th>
          <th scope="col" className="hide-below-md">
            <abbr title={t('games.goldDiff10Long')}>{t('games.goldDiff10')}</abbr>
          </th>
        </tr>
      </thead>
      <tbody>
        {games.map((g) => (
          <tr key={g.matchId ?? `${g.series?.id}-${g.series?.game}`}>
            <th scope="row" className="game-list__game">
              <span className="game-list__champ">
                <span className="champ-row__icon" aria-hidden="true">
                  <span>{g.champion.name.slice(0, 2)}</span>
                  <img src={championIcon(g.champion.id)} alt="" loading="lazy" onError={hideOnError} />
                </span>
                <span className="game-list__who">
                  <span className="game-list__champion">{g.champion.name}</span>
                  <span className="game-list__meta">
                    {formatDateTime(g.playedAt, lng, zone)}
                    {' · '}
                    {g.series ? (
                      <Link className="text-link" to={`${GAMES_PATH}/${g.series.id}?jogo=${g.series.game}`}>
                        {t('games.versus', { team: g.series.opponent.name, game: g.series.game })}
                      </Link>
                    ) : (
                      t(`queue.${g.queue === 'league' ? 'solo' : g.queue}`)
                    )}
                    {' · '}
                    {formatValue(g.duration, 'seconds', lng)}
                  </span>
                  {g.endGold && (g.endGold.lane !== null || g.endGold.team !== null) && (
                    <span className="game-list__meta game-list__gold">
                      {[
                        g.endGold.lane !== null && t('games.endGold.lane', { value: num(g.endGold.lane, signed) }),
                        g.endGold.team !== null && t('games.endGold.team', { value: num(g.endGold.team, signed) }),
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    </span>
                  )}
                  {g.badges.length > 0 && (
                    <span className="game-list__badges">
                      {g.badges.map((b) => (
                        <span key={b.key} className="chip chip--gold" title={t(`badge.game.${b.key}.tip`, { count: b.value })}>
                          {t(`badge.game.${b.key}.label`)}
                        </span>
                      ))}
                    </span>
                  )}
                </span>
              </span>
            </th>
            <td>
              <span className={g.win ? 'chip chip--success' : 'chip'}>
                <Icon name={g.win ? 'check' : 'cross'} />
                {g.win ? t('games.win') : t('games.loss')}
              </span>
            </td>
            <td className="game-list__kda">
              {t('games.kdaValue', { kills: g.kills, deaths: g.deaths, assists: g.assists })}
            </td>
            <td>{num(g.cs)}</td>
            <td className="hide-below-md">{num(g.gold, compact)}</td>
            <td className="hide-below-md">{num(g.damage, compact)}</td>
            <td className="hide-below-md">{num(g.visionScore)}</td>
            <td className="hide-below-md">{pct(g.killParticipation)}</td>
            <td className="hide-below-md">{pct(g.damageShare)}</td>
            <td className="hide-below-md">{num(g.csAt10)}</td>
            <td className="hide-below-md">{num(g.timeline?.goldDiff10 ?? null, { signDisplay: 'exceptZero' })}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}
