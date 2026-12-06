import type { CSSProperties, MouseEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { hideOnError } from '../art'
import { formatNumber } from '../format'
import { teamStyle } from '../season'
import { AXES, type PlayerRole, type PlayerSummary } from './api'
import { championArt, positionKey } from './card'
import { RankChip, Silhouette, StatList } from './PlayerCard'
import { MiniRadar } from './Radar'
import { morphName } from './transition'

// The mini radar's words: the three strongest axes with their scores
// ("Forte em Visão 92, Farm 80, Luta 74").
function useStrongest() {
  const { t } = useTranslation('players')
  return (scores: (number | null)[]) => {
    const top = AXES.map((axis, i) => ({ axis, score: scores[i] }))
      .filter((a): a is { axis: (typeof AXES)[number]; score: number } => a.score !== null)
      .sort((a, b) => b.score - a.score)
      .slice(0, 3)
    return t('miniRadar.strong', { axes: top.map((a) => `${t(`axis.${a.axis}`)} ${a.score}`).join(', ') })
  }
}

interface Props {
  player: PlayerSummary
  to: string // the player's page, with the list it sits in
  onOpen: (event: MouseEvent<HTMLAnchorElement>, to: string) => void
  byRole?: boolean // in a role group: the numbers at that role
}

// The small front of a player's card (design-manual → Mini card): one link
// to the player's page, the Nota Rakuzan in the art's corner as on the big
// card ("–" before enough championship games). In a role group it shows
// that role's champion, share and numbers (Role views, Role mini card).
export function MiniCard({ player, to, onOpen, byRole }: Props) {
  const { t } = useTranslation(['players', 'translation'])
  const strongest = useStrongest()
  const { team, overall, role } = player
  const mainChampion = (byRole ? role?.champion : null) ?? player.mainChampion
  const positionName = positionKey(player)

  return (
    <Link
      to={to}
      className="mini-card"
      style={{ ...(team ? teamStyle(team) : {}), viewTransitionName: morphName(player.id) } as CSSProperties}
      onClick={(event) => onOpen(event, to)}
    >
      <div className="mini-card__art">
        {player.imageUrl ? (
          <img className="mini-card__photo" src={player.imageUrl} alt="" loading="lazy" onError={hideOnError} />
        ) : mainChampion ? (
          <img src={championArt(mainChampion.id)} alt="" loading="lazy" onError={hideOnError} />
        ) : (
          <Silhouette className="mini-card__silhouette" />
        )}
        <span className="mini-card__overall" aria-hidden="true" data-waiting={overall.value === null || undefined}>
          {overall.value ?? t('overall.none')}
        </span>
        {team ? (
          <span className="tag mini-card__team" style={teamStyle(team)} aria-hidden="true">
            {team.tag}
          </span>
        ) : (
          <span className="chip chip--accent mini-card__team">{t('freeAgent')}</span>
        )}
      </div>
      <div className="mini-card__body">
        <span className="mini-card__title">
          <span className="mini-card__name">{player.nickname}</span>
          {player.radar && <MiniRadar view={player.radar.view} scores={player.radar.scores} summary={strongest(player.radar.scores)} />}
        </span>
        <span className="sr-only">
          {overall.value === null ? t('overall.srNone') : t('overall.sr', { value: overall.value })}
        </span>
        {byRole && role?.position ? (
          <RoleNumbers role={role} noAccount={player.status === 'no_riot_account'} />
        ) : (
          <>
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
          </>
        )}
      </div>
    </Link>
  )
}

// A role group's card body: the share chip, a second role with 20%+ of the
// games, then the games at the role (named by where they come from) and
// the win rate there.
function RoleNumbers({ role, noAccount }: { role: PlayerRole; noAccount: boolean }) {
  const { t, i18n } = useTranslation(['players', 'translation'])
  const lng = i18n.language
  const percent = (v: number) => formatNumber(v / 100, lng, { style: 'percent', maximumFractionDigits: 0 })
  const name = role.position ? t(`position.${role.position}`, { ns: 'translation' }) : ''
  const league = role.source === 'league'
  return (
    <>
      <span className="chip mini-card__share">
        {league && role.share !== null
          ? t('roleCard.league', { role: name, share: percent(role.share) })
          : t(`roleCard.${role.source === 'ranked' ? 'ranked' : 'roster'}`, { role: name })}
      </span>
      {role.also && (
        <span className="mini-card__also">
          {t('roleCard.also', { role: t(`position.${role.also.position}`, { ns: 'translation' }), share: percent(role.also.share) })}
        </span>
      )}
      {!league && noAccount ? (
        <span className="mini-card__note">{t('card.noAccount')}</span>
      ) : (
        <dl className="mini-card__stats mini-card__stats--two">
          <div>
            <dt>{t(`roleCard.games.${league ? 'league' : 'ranked'}`)}</dt>
            <dd>{formatNumber(role.games, lng)}</dd>
          </div>
          <div>
            <dt>{t('stat.winRate')}</dt>
            <dd>{role.games > 0 ? percent((role.wins / role.games) * 100) : t('stat.missing')}</dd>
          </div>
        </dl>
      )}
    </>
  )
}
