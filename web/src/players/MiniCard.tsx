import type { CSSProperties, MouseEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { hideOnError } from '../art'
import { teamStyle } from '../season'
import type { PlayerSummary } from './api'
import { championArt, JERSEY, playerPath, positionKey } from './card'
import { RankChip, Silhouette, StatList } from './PlayerCard'
import { morphName } from './transition'

interface Props {
  player: PlayerSummary
  from: string // the list it sits in: a team key or the free agents
  onOpen: (event: MouseEvent<HTMLAnchorElement>, to: string) => void
}

// The small front of a player's card (design-manual → Mini card): one link
// to the player's page.
export function MiniCard({ player, from, onOpen }: Props) {
  const { t } = useTranslation(['players', 'translation'])
  const to = playerPath(player, from)
  const { team, position, mainChampion } = player
  const positionName = positionKey(player)

  return (
    <Link
      to={to}
      className="mini-card"
      style={{ ...(team ? teamStyle(team) : {}), viewTransitionName: morphName(player.id) } as CSSProperties}
      onClick={(event) => onOpen(event, to)}
    >
      <div className="mini-card__art">
        {mainChampion ? (
          <img src={championArt(mainChampion.id)} alt="" loading="lazy" onError={hideOnError} />
        ) : (
          <Silhouette className="mini-card__silhouette" />
        )}
        {position && (
          <span className="mini-card__number" aria-hidden="true">
            {JERSEY[position]}
          </span>
        )}
        {team ? (
          <span className="tag mini-card__team" style={teamStyle(team)} aria-hidden="true">
            {team.tag}
          </span>
        ) : (
          <span className="chip chip--accent mini-card__team">{t('freeAgent')}</span>
        )}
      </div>
      <div className="mini-card__body">
        <span className="mini-card__name">{player.nickname}</span>
        <span className="mini-card__position">
          {positionName ? t(positionName, { ns: 'translation' }) : t('positionUnset')}
        </span>
        {player.status === 'no_riot_account' ? (
          <span className="mini-card__note">{t('card.noAccount')}</span>
        ) : (
          <>
            <RankChip front={player} />
            <StatList stats={player.stats} className="mini-card__stats" />
          </>
        )}
      </div>
    </Link>
  )
}
