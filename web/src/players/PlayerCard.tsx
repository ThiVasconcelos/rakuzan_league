import { type CSSProperties, type PointerEvent, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { hideOnError } from '../art'
import { formatNumber } from '../format'
import { teamStyle } from '../season'
import { AXES, type CardFront, type ChampionStats, type Highlight, type Profile, type Stats } from './api'
import { championArt, championIcon, type FrontData, JERSEY, positionKey, rankLabel } from './card'
import { Radar } from './Radar'
import { morphName } from './transition'

// Decorative: a head and shoulders where the champion art would be.
export function Silhouette({ className }: { className: string }) {
  return (
    <svg className={className} viewBox="0 0 100 100" aria-hidden="true">
      <circle cx="50" cy="36" r="17" />
      <path d="M16 100c0-22 15-36 34-36s34 14 34 36Z" />
    </svg>
  )
}

// KDA, CS/min and win rate; a missing value shows a dash.
export function StatList({ stats, className }: { stats: Stats; className: string }) {
  const { t, i18n } = useTranslation('players')
  const show = (v: number | null, options: Intl.NumberFormatOptions) =>
    v === null ? t('stat.missing') : formatNumber(v, i18n.language, options)
  return (
    <dl className={className}>
      <div>
        <dt>{t('stat.kda')}</dt>
        <dd>{show(stats.kda, { maximumFractionDigits: 2 })}</dd>
      </div>
      <div>
        <dt>{t('stat.csPerMin')}</dt>
        <dd>{show(stats.csPerMin, { minimumFractionDigits: 1, maximumFractionDigits: 1 })}</dd>
      </div>
      <div>
        <dt>{t('stat.winRate')}</dt>
        <dd>
          {show(stats.winRate === null ? null : stats.winRate / 100, { style: 'percent', maximumFractionDigits: 1 })}
        </dd>
      </div>
    </dl>
  )
}

// The rank as a chip, with "Flex" when the card fell back to the flex queue.
export function RankChip({ front }: { front: CardFront }) {
  const { t } = useTranslation('players')
  if (front.status === 'no_riot_account') return null
  const label = front.rank ? rankLabel(t, front.rank) : t('rank.unranked')
  return <span className="chip">{front.queue === 'flex' ? t('rank.flex', { rank: label }) : label}</span>
}

export function ChampionList({ champions }: { champions: ChampionStats[] }) {
  const { t, i18n } = useTranslation('players')
  return (
    <ul className="champ-list">
      {champions.map((c) => (
        <li key={c.id} className="champ-row">
          <span className="champ-row__icon">
            <span aria-hidden="true">{c.name.slice(0, 2)}</span>
            <img src={championIcon(c.id)} alt="" loading="lazy" onError={hideOnError} />
          </span>
          <span>
            <span className="champ-row__name">{c.name}</span>
            <span className="champ-row__games">{t('champion.games', { count: c.games })}</span>
          </span>
          <span className="champ-row__stat">
            {formatNumber(c.winRate / 100, i18n.language, { style: 'percent', maximumFractionDigits: 1 })}
            <small>{t('champion.winRate')}</small>
          </span>
          <span className="champ-row__stat">
            {formatNumber(c.kda, i18n.language, { maximumFractionDigits: 2 })}
            <small>{t('stat.kda')}</small>
          </span>
        </li>
      ))}
    </ul>
  )
}

export function Highlights({ highlights }: { highlights: Highlight[] }) {
  const { t, i18n } = useTranslation('players')
  const percent = (v: number) => formatNumber(v / 100, i18n.language, { style: 'percent', maximumFractionDigits: 1 })
  const text = (h: Highlight) => {
    switch (h.kind) {
      case 'axis':
        return t('highlight.axis', { axis: t(`axis.${h.axis}`), value: h.value })
      case 'champion':
        return t('highlight.champion', { champion: h.champion.name, winRate: percent(h.winRate), count: h.games })
      case 'pentakills':
        return t('highlight.pentakills', { count: h.count })
    }
  }
  return (
    <ul className="highlights">
      {highlights.map((h) => (
        <li key={text(h)} className="chip chip--accent">
          {text(h)}
        </li>
      ))}
    </ul>
  )
}

interface Props {
  front: FrontData
  profile?: Profile // the back's card; undefined while it loads
}

// The big flip card (design-manual → Player card). It carries the same
// view-transition-name as the player's mini card on the list.
export function PlayerCard({ front, profile }: Props) {
  const { t } = useTranslation(['players', 'translation'])
  const [flipped, setFlipped] = useState(false)
  const [tilting, setTilting] = useState(false)
  const tilt = useRef<HTMLDivElement>(null)
  const frontFlip = useRef<HTMLButtonElement>(null)
  const backFlip = useRef<HTMLButtonElement>(null)
  const turned = useRef(false) // focus follows only a flip the visitor made

  useEffect(() => {
    if (!turned.current) return
    ;(flipped ? backFlip : frontFlip).current?.focus({ preventScroll: true })
  }, [flipped])

  const flip = () => {
    turned.current = true
    setFlipped(!flipped)
  }

  const onPointerMove = (event: PointerEvent<HTMLDivElement>) => {
    const el = tilt.current
    if (!el || !matchMedia('(hover: hover) and (prefers-reduced-motion: no-preference)').matches) return
    const rect = el.getBoundingClientRect()
    const x = (event.clientX - rect.left) / rect.width
    const y = (event.clientY - rect.top) / rect.height
    el.style.setProperty('--tilt-x', `${((0.5 - y) * 10).toFixed(2)}deg`)
    el.style.setProperty('--tilt-y', `${((x - 0.5) * 12).toFixed(2)}deg`)
    el.style.setProperty('--sheen-x', `${(x * 100).toFixed(1)}%`)
    el.style.setProperty('--sheen-y', `${(y * 100).toFixed(1)}%`)
    setTilting(true)
  }
  const onPointerLeave = () => {
    tilt.current?.style.removeProperty('--tilt-x')
    tilt.current?.style.removeProperty('--tilt-y')
    setTilting(false)
  }

  const { team, position, mainChampion, status } = front
  const positionName = positionKey(front)
  const card = profile?.card
  const linked = status !== 'no_riot_account'
  const axes = AXES.map((a) => t(`axis.${a}`))
  const values = card ? AXES.map((a) => card.axes.ranked[a]) : []
  const hasAxes = values.some((v) => v !== null)

  return (
    <article
      className="player-card"
      aria-label={front.nickname}
      data-flipped={flipped || undefined}
      data-tilting={tilting || undefined}
      style={{ ...(team ? teamStyle(team) : {}), viewTransitionName: morphName(front.id) } as CSSProperties}
    >
      <div className="player-card__tilt" ref={tilt} onPointerMove={onPointerMove} onPointerLeave={onPointerLeave}>
        <div className="player-card__inner">
          <section className="player-card__face player-card__face--front" inert={flipped}>
            <div className="player-card__top">
              <span className="player-card__position">
                {positionName ? t(positionName, { ns: 'translation' }) : ''}
              </span>
              {team ? (
                <span className="tag" style={teamStyle(team)}>
                  <span aria-hidden="true">{team.tag}</span>
                  <span className="sr-only">{team.name}</span>
                </span>
              ) : (
                <span className="chip chip--accent">{t('freeAgent')}</span>
              )}
            </div>
            <div className="player-card__art">
              {mainChampion ? (
                <>
                  <span className="player-card__art-initial" aria-hidden="true">
                    {front.nickname.slice(0, 1)}
                  </span>
                  <img src={championArt(mainChampion.id)} alt="" onError={hideOnError} />
                  <span className="player-card__art-caption">{t('card.main', { champion: mainChampion.name })}</span>
                </>
              ) : (
                <Silhouette className="player-card__silhouette" />
              )}
              {position && (
                <span className="player-card__number" aria-hidden="true">
                  {JERSEY[position]}
                </span>
              )}
            </div>
            <div>
              <p className="player-card__name">{front.nickname}</p>
              <p className="player-card__meta">
                {front.riotId}
                <RankChip front={front} />
              </p>
            </div>
            {linked ? (
              <StatList stats={front.stats} className="player-card__stats" />
            ) : (
              <p className="player-card__note">{t('card.noAccount')}</p>
            )}
            {linked && (
              <button className="btn btn--ghost btn--sm player-card__flip" type="button" ref={frontFlip} onClick={flip}>
                {t('card.flip')}
              </button>
            )}
          </section>
          <section className="player-card__face player-card__face--back" inert={!flipped}>
            <div className="player-card__head">
              <h2>{t('card.performance')}</h2>
              {card?.queue && (
                <span className="t-caption text-muted">
                  {t('card.games', { queue: t(`queue.${card.queue}`), count: card.games })}
                </span>
              )}
            </div>
            {card ? (
              <>
                <Radar
                  axes={axes}
                  series={hasAxes ? [{ name: t('radar.ranked'), values }] : []}
                  shown={flipped}
                  caption={t('radar.caption')}
                  heading={t('radar.attribute')}
                  empty={t('radar.notEnough')}
                />
                {!hasAxes && <p className="player-card__note">{t('radar.notEnoughNote', { min: profile?.minGames })}</p>}
                {card.topChampions.length > 0 && <ChampionList champions={card.topChampions} />}
                {card.highlights.length > 0 && <Highlights highlights={card.highlights} />}
              </>
            ) : (
              <div className="player-card__loading skeleton" role="status">
                <span className="sr-only">{t('state.loading', { ns: 'translation' })}</span>
              </div>
            )}
            <button className="btn btn--ghost btn--sm player-card__flip" type="button" ref={backFlip} onClick={flip}>
              {t('card.flipBack')}
            </button>
          </section>
        </div>
      </div>
    </article>
  )
}
