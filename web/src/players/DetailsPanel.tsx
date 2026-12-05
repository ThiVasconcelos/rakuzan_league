import { useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSeason } from '../api'
import { hideOnError } from '../art'
import { Dialog } from '../components/Dialog'
import { Icon } from '../components/Icon'
import { type DetailGroup, type DetailStat, type Details, type Lane, useDetails, useGames, type View } from './api'
import { championIcon, formatValue } from './card'
import { ErrorState } from './ErrorState'
import { GameList } from './GameList'
import { InfoTip } from './InfoTip'
import { TimelineBlock } from './Timeline'

// Every detail stat the panel knows (docs/riot_data.md → Details), so each
// has its locale label and tip; a key a newer API adds stays hidden until
// it gets words.
const STAT_KEYS = [
  'kills', 'deaths', 'assists', 'kda', 'killParticipation', 'takedownsPerMin', 'doubleKills', 'tripleKills',
  'quadraKills', 'pentaKills', 'firstBlood', 'soloKills', 'outnumberedKills', 'pickKillsWithAlly', 'immobilizeAndKill',
  'killsNearEnemyTurret', 'killsUnderOwnTurret', 'aces', 'perfectGames', 'ccPerMin', 'immobilizationsPerMin',
  'skillshotsHitPerMin', 'earlySkillshotsHit', 'skillshotsDodgedPerMin', 'quickDodgesPerMin', 'castsQ', 'castsW',
  'castsE', 'castsR', 'summonerCasts',
  'damage', 'damagePerMin', 'damageShare', 'physicalShare', 'magicShare', 'trueShare', 'buildingDamagePerMin',
  'epicMonsterDamagePerMin',
  'deathsPerMin', 'deadShare', 'damageTakenPerMin', 'mitigatedPerMin', 'damageTakenShare', 'healPerMin', 'timeDead',
  'longestAlive', 'lowHpSurvivals', 'ccSurvivals', 'bigHitSurvivals',
  'allyHealPerMin', 'allyShieldPerMin', 'saves', 'supportQuest',
  'csPerMin', 'laneCsPerMin', 'jungleCsPerMin', 'gold', 'goldPerMin', 'bountyGold', 'enemyJungleCs', 'buffsStolen',
  'scuttles',
  'visionScore', 'visionPerMin', 'wardsPlacedPerMin', 'controlWardsBought', 'controlWardsPlaced', 'wardsKilledPerMin',
  'visionVsLaneOpponent',
  'turretTakedowns', 'plates', 'firstTower', 'inhibitorTakedowns', 'nexusTakedowns', 'dragonTakedowns', 'dragonSoul',
  'elders', 'baronTakedowns', 'heraldTakedowns', 'voidgrubs', 'turretShare', 'epicShare', 'steals',
  'csAt10', 'maxCsLead', 'aheadAfterLaning', 'maxLevelLead', 'aheadEarlyLaning', 'earlyTakedowns', 'levelOneTakedowns',
  'gankKills', 'roamKills',
] as const
type StatKey = (typeof STAT_KEYS)[number]
const statKey = (key: string): StatKey | undefined => STAT_KEYS.find((k) => k === key)

const GROUP_KEYS = ['combat', 'damage', 'survival', 'team', 'farm', 'vision', 'objectives', 'early'] as const
type GroupKey = (typeof GROUP_KEYS)[number]
const groupKey = (key: string): GroupKey | undefined => GROUP_KEYS.find((k) => k === key)

interface Props {
  playerId: number
  nickname: string
  open: boolean
  view: View
  views: View[] // the views this player has: ranked with a Riot account, league with championship games
  onView: (view: View) => void
  champion: string // the champion filter's Data Dragon id; "" for every champion
  onChampion: (champion: string) => void
  onClose: () => void
}

// "Mais detalhes" (design-manual → Details panel): every stat we collect, in
// the user's groups, beside the position's reference; the timeline; the
// latest games. A dialog in the URL, so a link opens it and Back closes it.
export function DetailsPanel({ playerId, nickname, open, onClose, ...content }: Props) {
  const { t } = useTranslation('players')
  return (
    <Dialog open={open} onClose={() => open && onClose()} title={t('panel.title', { name: nickname })} className="details-panel">
      <button type="button" className="btn btn--ghost btn--sm details-panel__close" onClick={onClose}>
        <Icon name="cross" />
        <span className="sr-only">{t('panel.close')}</span>
      </button>
      {open && <PanelContent playerId={playerId} {...content} />}
    </Dialog>
  )
}

// Mounted only while open: the season's time zone for the game dates.
function PanelContent({ playerId, view, views, onView, champion, onChampion }: Omit<Props, 'nickname' | 'open' | 'onClose'>) {
  const { t } = useTranslation('players')
  const [season] = useSeason()
  return (
    <>
      {views.length > 1 && (
        <div className="segmented" role="group" aria-label={t('view.label')}>
          {views.map((v) => (
            <button key={v} type="button" className="segmented__option" aria-pressed={view === v} onClick={() => onView(v)}>
              {t(`view.${v}`)}
            </button>
          ))}
        </div>
      )}
      <DetailsBody
        key={view}
        playerId={playerId}
        view={view}
        champion={champion}
        onChampion={onChampion}
        timeZone={season.status === 'ready' ? season.season.timezone : undefined}
      />
    </>
  )
}

interface BodyProps {
  playerId: number
  view: View
  champion: string
  onChampion: (champion: string) => void
  timeZone?: string
}

function DetailsBody({ playerId, view, champion, onChampion, timeZone }: BodyProps) {
  const { t } = useTranslation(['players', 'translation'])
  // Every champion's numbers hold the filter's options, so the filter stays
  // put while one champion's numbers load.
  const [all] = useDetails(playerId, view)
  const [details, retry] = useDetails(playerId, view, champion)
  const [games, retryGames] = useGames(playerId, view, champion)
  // A champion this view does not offer (a link, or one kept from the other
  // view): back to every champion.
  const offered = !(details.status === 'error' && details.code === 'too_few_champion_games')
  useEffect(() => {
    if (!offered) onChampion('')
  }, [offered, onChampion])

  const filter = all.status === 'ready' && all.value.status === 'ok' && (
    <ChampionFilter details={all.value} champion={champion} onChampion={onChampion} />
  )
  if (details.status === 'loading' || !offered) {
    return (
      <div className="details-panel__body details-panel__body--loading" aria-busy="true">
        {filter}
        <p className="sr-only" role="status">
          {t('state.loading', { ns: 'translation' })}
        </p>
        <div className="details-panel__skeleton skeleton" aria-hidden="true" />
      </div>
    )
  }
  if (details.status === 'error') {
    return (
      <div className="details-panel__body">
        {filter}
        <ErrorState code={details.code} retry={retry} />
      </div>
    )
  }
  const d = details.value
  const position = d.position ? t(`position.${d.position}`, { ns: 'translation' }) : t('panel.anyPosition')
  return (
    <div className="details-panel__body">
      {filter}
      <p className="details-panel__summary">
        <Summary details={d} position={position} />
      </p>
      {d.status === 'ok' && (
        <>
          {d.groups.map((g, i) => (
            <StatGroupBlock key={g.key} group={g} view={view} first={i === 0} />
          ))}
          <section className="details-panel__section" aria-labelledby={`details-${view}-timeline`}>
            <h3 className="details-panel__title" id={`details-${view}-timeline`}>
              {t('timeline.title')}
            </h3>
            {d.timeline ? (
              <>
                <p className="details-panel__note">{t('timeline.games', { count: d.timeline.games })}</p>
                <TimelineBlock timeline={d.timeline} view={view} />
              </>
            ) : (
              <p className="details-panel__note">
                {d.champion
                  ? t(`timeline.noneChampion.${view}`, { champion: d.champion.name, position })
                  : t(`timeline.none.${view}`)}
              </p>
            )}
          </section>
        </>
      )}
      {d.status !== 'no_riot_account' && (
        <section className="details-panel__section" aria-labelledby={`details-${view}-games`}>
          <h3 className="details-panel__title" id={`details-${view}-games`}>
            {d.champion
              ? t(`games.titleChampion.${view}`, { champion: d.champion.name, position })
              : t(`games.title.${view}`)}
          </h3>
          {games.status === 'loading' ? (
            <div className="details-panel__skeleton skeleton" aria-hidden="true" />
          ) : games.status === 'error' ? (
            <ErrorState code={games.code} retry={retryGames} />
          ) : games.value.length === 0 ? (
            <p className="details-panel__note">{t(`games.none.${view}`)}</p>
          ) : (
            <GameList games={games.value} timeZone={timeZone} />
          )}
        </section>
      )}
    </div>
  )
}

// Which games the numbers come from, and what they are compared with.
function Summary({ details: d, position }: { details: Details; position: string }) {
  const { t } = useTranslation('players')
  if (d.status === 'no_riot_account') return t('panel.noRiotAccount')
  if (d.status === 'no_games') return t(`panel.noGames.${d.view}`)
  const champion = d.champion?.name
  if (d.view === 'league') {
    return champion
      ? t('panel.summaryLeagueChampion', { count: d.games, position, champion })
      : t('panel.summaryLeague', { count: d.games, position })
  }
  const values = { count: d.games, queue: t(`queue.${d.queue ?? 'solo'}`), position, benchmark: d.benchmark }
  return champion ? t('panel.summaryRankedChampion', { ...values, champion }) : t('panel.summaryRanked', values)
}

// The view's champion filter (design-manual → Details panel, Champion
// filter): "All", then every champion the view offers, most played first,
// each with its games — and its position when it is measured at another
// one than the view's; the tip says which champions it offers and why, so
// a ranked view with "All" alone explains itself.
function ChampionFilter({ details: d, champion, onChampion }: { details: Details; champion: string; onChampion: (c: string) => void }) {
  const { t } = useTranslation(['players', 'translation'])
  const box = useRef<HTMLDivElement>(null)
  const group = useRef<HTMLDivElement>(null)
  const label = t('championFilter.label')
  // The chosen champion in sight, also when a link picked one past the edge.
  useEffect(() => {
    const scroller = group.current
    const pressed = scroller?.querySelector('[aria-pressed="true"]')
    if (!scroller || !pressed) return
    const outer = scroller.getBoundingClientRect()
    const inner = pressed.getBoundingClientRect()
    if (inner.left < outer.left || inner.right > outer.right) {
      scroller.scrollLeft += inner.left - outer.left - (outer.width - inner.width) / 2
    }
  }, [champion])
  const option = (id: string, name: string, games: number, icon: boolean, lane?: Lane) => {
    const position = lane && lane !== d.position ? t(`position.${lane}`, { ns: 'translation' }) : undefined
    const values = { champion: name, count: games, position }
    return (
      <button
        key={id}
        type="button"
        className="segmented__option"
        aria-pressed={champion === id}
        aria-label={position ? t('championFilter.optionAt', values) : t('championFilter.option', values)}
        onClick={() => onChampion(id)}
      >
        {icon && (
          <span className="champ-row__icon segmented__champ" aria-hidden="true">
            <span>{name.slice(0, 2)}</span>
            <img src={championIcon(id)} alt="" loading="lazy" onError={hideOnError} />
          </span>
        )}
        {name}
        <span className="segmented__count">{position ? t('championFilter.countAt', values) : games}</span>
      </button>
    )
  }
  return (
    <div className="champion-filter" ref={box}>
      <span className="champion-filter__label">
        {label}
        <InfoTip label={label} avoid={box}>
          {t(`championFilter.tip.${d.view}`, {
            count: d.minChampionGames,
            queue: t(`queue.${d.queue ?? 'solo'}`),
          })}
        </InfoTip>
      </span>
      <div className="segmented segmented--scroll" role="group" aria-label={label} ref={group}>
        {option('', t('championFilter.all'), d.games, false)}
        {d.champions.map((c) => option(c.id, c.name, c.games, true, c.position))}
      </div>
    </div>
  )
}

// One of the user's groups: a heading that folds it (folded below md but
// the first) and a grid of its stats.
function StatGroupBlock({ group, view, first }: { group: DetailGroup; view: View; first: boolean }) {
  const { t } = useTranslation('players')
  const id = useId()
  const [open, setOpen] = useState(() => first || matchMedia('(min-width: 768px)').matches)
  const key = groupKey(group.key)
  const stats = group.stats.filter((s) => statKey(s.key) !== undefined)
  if (!key || stats.length === 0) return null
  const name = t(`statGroup.${key}.name`)
  return (
    <section className="stat-group" data-open={open || undefined}>
      <h3 className="stat-group__head">
        <button type="button" className="stat-group__toggle" aria-expanded={open} aria-controls={id} onClick={() => setOpen(!open)}>
          <Icon name="chevron-right" />
          {name}
          <span className="stat-group__count">{t('statGroup.count', { count: stats.length })}</span>
        </button>
        <InfoTip label={name}>{t(`statGroup.${key}.tip`)}</InfoTip>
      </h3>
      <dl className="stat-grid" id={id} hidden={!open}>
        {stats.map((s) => (
          <StatCell key={s.key} stat={s} view={view} />
        ))}
      </dl>
    </section>
  )
}

function StatCell({ stat, view }: { stat: DetailStat; view: View }) {
  const { t, i18n } = useTranslation('players')
  const box = useRef<HTMLDivElement>(null)
  const key = statKey(stat.key)
  if (!key) return null
  const lng = i18n.language
  const value = (v: number) => t(`unit.${stat.unit}`, { value: formatValue(v, stat.unit, lng) })
  const label = t(`stat.detail.${key}.label`)
  const agg =
    stat.agg === 'total'
      ? t('agg.total', { perGame: stat.perGame === null ? t('stat.missing') : formatValue(stat.perGame, 'count', lng) })
      : stat.agg === 'mean' && view === 'league'
        ? t('agg.leagueMean')
        : t(`agg.${stat.agg}`)
  // A total's reference is a rate per game, like its own perGame.
  const reference =
    stat.reference === null
      ? null
      : stat.agg === 'total'
        ? t('agg.perGame', { value: formatValue(stat.reference, 'count', lng) })
        : value(stat.reference)
  return (
    <div className="stat" ref={box}>
      <dt className="stat__label">
        {label}
        <InfoTip label={label} avoid={box}>
          {t(`stat.detail.${key}.tip`)} {agg} {t('agg.games', { count: stat.games })}{' '}
          {reference !== null && t(`reference.${view}`, { value: reference })}{' '}
          {stat.axis && t('agg.axis', { axis: t(`axis.${stat.axis}`) })}
        </InfoTip>
      </dt>
      <dd className="stat__value">
        {value(stat.value)}
        {stat.agg === 'total' && stat.perGame !== null && (
          <span className="stat__per-game">{t('agg.perGame', { value: formatValue(stat.perGame, 'count', lng) })}</span>
        )}
      </dd>
      {reference !== null && <dd className="stat__ref">{t(`referenceShort.${view}`, { value: reference })}</dd>}
    </div>
  )
}
