import { type CSSProperties, type PointerEvent, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { hideOnError } from '../art'
import { TeamTag } from '../components/TeamTag'
import { formatNumber } from '../format'
import { teamStyle } from '../season'
import {
  AXES,
  AXIS_KIND,
  type Axis,
  type AxisMetric,
  type AxisSeries,
  type AxisValue,
  type CardFront,
  type ChampionStats,
  type Highlight,
  type Lane,
  type Overall,
  type Profile,
  type Stats,
  type View,
} from './api'
import { championArt, championIcon, formatValue, type FrontData, positionKey, rankLabel, useOverallText } from './card'
import { InfoTip } from './InfoTip'
import { Radar, type RadarAxis, type RadarSeries } from './Radar'
import { AnchorLine } from './RefBar'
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

const STATS = ['kda', 'csPerMin', 'winRate'] as const

// KDA, CS/min and win rate; a missing value shows a dash. With explain, each
// label carries its info tooltip (the big card; a mini card is a link).
export function StatList({ stats, className, explain }: { stats: Stats; className: string; explain?: boolean }) {
  const { t, i18n } = useTranslation('players')
  const show = (key: (typeof STATS)[number]) => {
    const v = stats[key]
    if (v === null) return t('stat.missing')
    if (key === 'winRate') return formatNumber(v / 100, i18n.language, { style: 'percent', maximumFractionDigits: 1 })
    return formatNumber(v, i18n.language, key === 'kda' ? { maximumFractionDigits: 2 } : { minimumFractionDigits: 1, maximumFractionDigits: 1 })
  }
  return (
    <dl className={className}>
      {STATS.map((key) => (
        <StatItem key={key} label={t(`stat.${key}`)} value={show(key)} tip={explain ? t(`stat.tip.${key}`) : undefined} />
      ))}
    </dl>
  )
}

function StatItem({ label, value, tip }: { label: string; value: string; tip?: string }) {
  const box = useRef<HTMLDivElement>(null)
  return (
    <div ref={box}>
      <dt>
        {label}
        {tip && (
          <InfoTip label={label} avoid={box} prefer="above">
            {tip}
          </InfoTip>
        )}
      </dt>
      <dd>{value}</dd>
    </div>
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
        return t('highlight.axis', { axis: t(`axis.${h.axis}`), value: h.value, view: t(`view.${h.view}`) })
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

// The Nota Rakuzan in a card's corner: the value, or a muted "–" before
// enough championship games; its tip says what it is and where it stands.
function OverallCorner({ overall }: { overall: Overall }) {
  const { t } = useTranslation('players')
  const status = useOverallText(overall)
  const box = useRef<HTMLDivElement>(null)
  const label = t('overall.label')
  return (
    <div className="overall" ref={box} data-waiting={overall.value === null || undefined}>
      <span className="overall__value">{overall.value ?? t('overall.none')}</span>
      <span className="overall__label">
        {label}
        <InfoTip label={label} avoid={box}>
          <strong>{label}</strong> {t('overall.tip')} <em>{status}</em> {t('overall.caption')}
        </InfoTip>
      </span>
      {overall.status === 'provisional' && <span className="overall__tag">{t('overall.provisional')}</span>}
      {overall.value === null && <span className="sr-only">{status}</span>}
    </div>
  )
}

// A metric's real value with its unit: "8,3 CS/min", "52%".
function useMetricText() {
  const { t, i18n } = useTranslation('players')
  return (m: Pick<AxisMetric, 'key' | 'value' | 'unit'>) =>
    t(`metric.${metricKey(m.key)}`, { value: formatValue(m.value, m.unit, i18n.language) })
}

const METRICS = [
  'killParticipation',
  'takedownsPerMin',
  'damagePerMin',
  'damageShare',
  'deathsPerMin',
  'deadShare',
  'csPerMin',
  'goldPerMin',
  'visionPerMin',
  'controlWardsPerMin',
  'wardsKilledPerMin',
  'csAt10',
  'maxCsLead',
  'laningLead',
  'skillshotsHitPerMin',
  'skillshotsDodgedPerMin',
  'quickDodgesPerMin',
] as const
type MetricKey = (typeof METRICS)[number]
// An unknown key (a newer API) reads as a generic value.
const metricKey = (key: string): MetricKey | 'other' => METRICS.find((k) => k === key) ?? 'other'

// A unit like "mortes/min" may wrap after its slash on a narrow card.
const breakAfterSlash = (text: string) =>
  text.split('/').flatMap((part, i, all) => (i < all.length - 1 ? [`${part}/`, <wbr key={i} />] : [part]))

// The radar's axes for the shown series: each label names the axis, the
// focused series' score and, on a standard axis, its headline real value.
function useRadarAxes(series: RadarSeries[], focus: View, all: Record<View, AxisSeries | null>): RadarAxis[] {
  const { t, i18n } = useTranslation('players')
  const metricText = useMetricText()
  // The focused series' metrics on their number lines: floor, typical and
  // excellence from the benchmarks (design-manual → Role views).
  const anchorLines = (v: AxisValue | null) =>
    v?.metrics.map((m) => {
      if (!m.anchors) return null
      const at = (x: number) => formatValue(x, m.unit, i18n.language)
      return (
        <span key={m.key} className="info-tip__metric">
          {metricText(m)}
          <AnchorLine value={m.value} anchors={m.anchors} view={focus} />
          <span className="ref-bar__legend">
            {t('radar.anchors', { floor: at(m.anchors.floor), typical: at(m.anchors.typical), excellence: at(m.anchors.excellence) })}
          </span>
        </span>
      )
    })
  const reading = (name: string, v: AxisValue | null, view: View, axis: Axis) => {
    if (!v) return t('radar.readingMissing', { series: name, reason: t(`missing.${all[view]?.missing?.[axis] ?? 'not_enough_games'}`) })
    const headline = AXIS_KIND[axis] === 'standard' && v.metrics[0] ? metricText(v.metrics[0]) : ''
    return headline
      ? t('radar.readingValue', { series: name, score: v.score, value: headline })
      : t('radar.reading', { series: name, score: v.score })
  }

  return AXES.map((axis, i) => {
    const name = t(`axis.${axis}`)
    const kind = AXIS_KIND[axis]
    const focused = series.find((s) => s.view === focus)?.values[i] ?? null
    const headline = kind === 'standard' ? focused?.metrics[0] : undefined
    return {
      name,
      readout: t('radar.readout', { axis: name, readings: series.map((s) => reading(s.name, s.values[i], s.view, axis)).join('; ') }),
      label: (
        <>
          <span className="radar__label-name">{name}</span>
          <span className="radar__label-score" data-missing={!focused || undefined}>
            {focused ? focused.score : t('stat.missing')}
            {focused?.small && <span className="sample-mark" aria-hidden="true" />}
          </span>
          {headline && <span className="radar__label-value">{breakAfterSlash(metricText(headline))}</span>}
        </>
      ),
      tip: (
        <>
          <strong>{name}</strong> {t(`axisTip.${axis}`)} {t(`kind.${kind}`)}
          {series.map((s) => {
            const v = s.values[i]
            return (
              <span key={s.view} className="info-tip__line" data-series={s.view}>
                {v
                  ? t('radar.tipValue', {
                      series: s.name,
                      score: v.score,
                      metrics: v.metrics.map((m) => t('radar.metricScore', { value: metricText(m), score: m.score })).join(' · '),
                      count: v.games,
                    })
                  : reading(s.name, null, s.view, axis)}
                {v?.small && ` ${t('radar.small')}`}
              </span>
            )
          })}
          {anchorLines(focused)}
        </>
      ),
    }
  })
}

interface Props {
  front: FrontData
  profile?: Profile // the back's card; undefined while it loads
  onDetails?: (view: View) => void // opens "Mais detalhes" on a view
  view?: View // the page's view: the series in focus when the card has it
  onView?: (view: View) => void // the back's series switch sets the page's view
  role?: string // the page's role: another one grows the radar again
}

// The big flip card (design-manual → Player card): one fixed size, both
// faces; the back scrolls inside itself. It carries the same
// view-transition-name as the player's mini card on the list.
export function PlayerCard({ front, profile, onDetails, view, onView, role }: Props) {
  const { t } = useTranslation(['players', 'translation'])
  const [flipped, setFlipped] = useState(false)
  const [tilting, setTilting] = useState(false)
  const tilt = useRef<HTMLDivElement>(null)
  const frontFlip = useRef<HTMLButtonElement>(null)
  const backFlip = useRef<HTMLButtonElement>(null)
  const scroller = useRef<HTMLDivElement>(null)
  const turned = useRef(false) // focus follows only a flip the visitor made

  const card = profile?.card
  const all: Record<View, AxisSeries | null> = { ranked: card?.axes.ranked ?? null, league: card?.axes.league ?? null }
  const rankedShown = all.ranked !== null && AXES.some((a) => all.ranked?.values[a])
  const [picked, setPicked] = useState<View | undefined>()
  const asked = view ?? picked
  const focus: View =
    asked === 'league' && all.league ? 'league' : asked === 'ranked' && rankedShown ? 'ranked' : rankedShown || !all.league ? 'ranked' : 'league'
  const pick = onView ?? setPicked

  useEffect(() => {
    if (!turned.current) return
    ;(flipped ? backFlip : frontFlip).current?.focus({ preventScroll: true })
  }, [flipped])

  // Each flip shows the back from its top.
  useEffect(() => {
    if (scroller.current) scroller.current.scrollTop = 0
  }, [flipped])

  // The fade at a cut edge: only where more content hides.
  useLayoutEffect(() => {
    const el = scroller.current
    if (!el) return
    const mark = () => {
      el.toggleAttribute('data-more-above', el.scrollTop > 1)
      el.toggleAttribute('data-more-below', el.scrollTop + el.clientHeight < el.scrollHeight - 1)
    }
    mark()
    const observer = new ResizeObserver(mark)
    observer.observe(el)
    for (const child of el.children) observer.observe(child)
    el.addEventListener('scroll', mark, { passive: true })
    return () => {
      observer.disconnect()
      el.removeEventListener('scroll', mark)
    }
  }, [card, focus])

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

  const { team, mainChampion, status, overall } = front
  const positionName = positionKey(front)
  const linked = status !== 'no_riot_account'
  // A card with no Riot account still turns once championship games exist.
  const flippable = linked || all.league !== null || overall.status !== 'no_games'

  const series: RadarSeries[] = (['ranked', 'league'] as const).flatMap((view) => {
    const s = all[view]
    if (!s || (view === 'ranked' && !rankedShown)) return []
    return [{ view, name: t(`view.${view}`), values: AXES.map((a) => s.values[a] ?? null) }] // an axis the payload lacks is a gap
  })
  const axes = useRadarAxes(series, focus, all)
  const focused = all[focus]
  const switchable = rankedShown && all.league !== null
  const position = (p: Lane | null) => (p ? t(`position.${p}`, { ns: 'translation' }) : '')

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
              <div className="player-card__corner">
                <OverallCorner overall={overall} />
                {positionName && <span className="player-card__position">{t(positionName, { ns: 'translation' })}</span>}
              </div>
              {team ? (
                <>
                  <TeamTag team={team} className="player-card__team" />
                  <span className="sr-only">{team.name}</span>
                </>
              ) : (
                <span className="chip chip--accent player-card__team">{t('freeAgent')}</span>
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
              <StatList stats={front.stats} className="player-card__stats" explain />
            ) : (
              <p className="player-card__note">{t('card.noAccount')}</p>
            )}
            {flippable && (
              <button className="btn btn--ghost btn--sm player-card__flip" type="button" ref={frontFlip} onClick={flip}>
                {t('card.flip')}
              </button>
            )}
          </section>
          {flippable && (
            <section className="player-card__face player-card__face--back" inert={!flipped} aria-labelledby={`card-${front.id}-back`}>
              <div className="player-card__head">
                <h2 id={`card-${front.id}-back`}>{t('card.performance')}</h2>
                {focused && (
                  <span className="t-caption text-muted">
                    {focus === 'ranked' && card?.queue
                      ? t('card.games', { queue: t(`queue.${card.queue}`), count: focused.games })
                      : t('card.leagueGames', { count: focused.games })}
                  </span>
                )}
              </div>
              {card ? (
                <>
                  <div
                    className="player-card__scroll"
                    ref={scroller}
                    tabIndex={0}
                    role="region"
                    aria-labelledby={`card-${front.id}-back`}
                  >
                    {switchable ? (
                      <div className="segmented" role="group" aria-label={t('view.label')}>
                        {(['ranked', 'league'] as const).map((v) => (
                          <button key={v} type="button" className="segmented__option" aria-pressed={focus === v} onClick={() => pick(v)}>
                            {t(`view.${v}`)}
                          </button>
                        ))}
                      </div>
                    ) : (
                      all.league === null && <p className="player-card__note">{t('view.noLeague')}</p>
                    )}
                    {series.length > 0 && (
                      <Radar
                        axes={axes}
                        series={series}
                        focus={focus}
                        shown={flipped}
                        replay={role}
                        caption={t('radar.caption')}
                        heading={t('radar.attribute')}
                        empty={t('radar.notEnough')}
                        small={t('radar.smallKey')}
                      />
                    )}
                    {focused && series.some((s) => s.view === focus) ? (
                      <p className="player-card__note">
                        {focus === 'ranked'
                          ? t('view.rankedLine', { count: focused.games, position: position(focused.position) })
                          : t('view.leagueLine', { count: focused.games, position: position(focused.position) })}
                        {focus === 'ranked' && card.queue === 'flex' && <> {t('view.flexLine')}</>}
                      </p>
                    ) : (
                      linked && <p className="player-card__note">{t('radar.notEnoughNote', { min: profile?.minGames })}</p>
                    )}
                    {card.topChampions.length > 0 && <ChampionList champions={card.topChampions} />}
                    {card.highlights.length > 0 && <Highlights highlights={card.highlights} />}
                  </div>
                  <div className="player-card__actions">
                    {onDetails && (
                      <button className="btn btn--ghost btn--sm" type="button" aria-haspopup="dialog" onClick={() => onDetails(focus)}>
                        {t('card.details')}
                      </button>
                    )}
                    <button className="btn btn--ghost btn--sm player-card__flip" type="button" ref={backFlip} onClick={flip}>
                      {t('card.flipBack')}
                    </button>
                  </div>
                </>
              ) : (
                <>
                  <div className="player-card__loading skeleton" role="status">
                    <span className="sr-only">{t('state.loading', { ns: 'translation' })}</span>
                  </div>
                  <button className="btn btn--ghost btn--sm player-card__flip" type="button" ref={backFlip} onClick={flip}>
                    {t('card.flipBack')}
                  </button>
                </>
              )}
            </section>
          )}
        </div>
      </div>
    </article>
  )
}
