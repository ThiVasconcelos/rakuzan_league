import { type ReactNode, type TouchEvent, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useLocation, useNavigate, useParams, useSearchParams } from 'react-router'
import { Footer } from '../components/Footer'
import { Icon } from '../components/Icon'
import { Nav } from '../components/Nav'
import { TeamLink } from '../components/TeamTag'
import { formatNumber } from '../format'
import { flowLink } from '../join/paths'
import { PLAYERS_PATH } from '../routes'
import {
  byRole,
  type ErrorCode,
  gamesAll,
  type RoleGames,
  gamesAt,
  type Lane,
  type Overall,
  type PlayerSummary,
  prefetchProfile,
  type Profile,
  type Rank,
  usePlayers,
  useProfile,
  VIEWS,
  type View,
} from './api'
import { ALL_ROLE, CHAMPION_PARAM, DETAILS_PARAM, FREE_AGENTS, type FrontData, PAGE_VIEW_PARAM, ROLES_TAB, ROLE_PARAM, type Role, SORT_OVERALL, SORT_PARAM, TAB_PARAM, VIEW_PARAM, frontOf, listRole, playerPath, positionKey, rankLabel, roleAnchor, roleOfParam, roleParam, roleView, teamKey, useOverallText } from './card'
import { ChampionTableBlock } from './ChampionTable'
import { DetailsPanel } from './DetailsPanel'
import { ErrorState } from './ErrorState'
import { HeadlineTiles, LengthTable, RecentForm } from './Headlines'
import { InfoTip } from './InfoTip'
import { MatchupsBlock } from './Matchups'
import { Highlights, PlayerCard } from './PlayerCard'
import { RoleStrip } from './RoleStrip'
import { PlayerRecordsBlock } from './Records'
import { TogetherBlock } from './Together'
import { arrived, morph } from './transition'
import { ViewSwitch } from './ViewSwitch'
import './players.css'

// A horizontal swipe longer than this, and mostly sideways, changes player.
const SWIPE_PX = 60

// Where the players page shows a list: a team's group, the free agents tab,
// or a role's group on the Funções tab, in its order.
function listPath(from: string): string {
  if (from === FREE_AGENTS) return `${PLAYERS_PATH}?${TAB_PARAM}=${FREE_AGENTS}`
  const role = listRole(from)
  if (role === undefined) return `${PLAYERS_PATH}#${from}`
  const sort = role.sort === 'overall' ? `&${SORT_PARAM}=${SORT_OVERALL}` : ''
  return `${PLAYERS_PATH}?${TAB_PARAM}=${ROLES_TAB}${sort}#${roleAnchor(role.position)}`
}

// The list a player belongs to: their team, or the free agents.
const homeList = (p: Pick<PlayerSummary, 'team'>) => (p.team ? teamKey(p.team) : FREE_AGENTS)

// Whether a player is in a list: a role group, or their home list.
const inList = (p: PlayerSummary, list: string) => {
  const role = listRole(list)
  return role === undefined ? homeList(p) === list : (p.role?.position ?? null) === role.position
}

// The players of a list in the order its page shows them.
function listPlayers(players: PlayerSummary[], list: string): PlayerSummary[] {
  const role = listRole(list)
  if (role === undefined) return players.filter((p) => homeList(p) === list)
  return byRole(players, role.sort, true).find((g) => g.position === role.position)?.players ?? []
}

const isTyping = (el: EventTarget | null) =>
  el instanceof HTMLElement && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName))

// The arrow keys belong to the page only: not while the visitor types, and
// not behind a modal dialog (the account menu) or to a key already handled.
const keysForPage = (event: KeyboardEvent) =>
  !event.defaultPrevented &&
  !event.altKey &&
  !event.ctrlKey &&
  !event.metaKey &&
  !event.shiftKey &&
  !isTyping(event.target) &&
  document.querySelector('dialog:modal') === null

// What the page keeps in history state: whether the visitor came from the
// list (Back returns there) and whether they opened "Mais detalhes" here
// (closing it goes back too).
interface PageState {
  fromList?: boolean
  details?: boolean
}

// A player's page (docs/players.md): the big flip card, the details beside
// it, and previous / next through the list the visitor came from;
// ?detalhes=ranqueadas|campeonato opens "Mais detalhes".
export default function PlayerPage() {
  const { t } = useTranslation(['players', 'translation'])
  const { idSlug = '' } = useParams()
  const [params] = useSearchParams()
  const location = useLocation()
  const navigate = useNavigate()
  const [listState] = usePlayers()

  const idText = idSlug.split('-')[0]
  const id = /^[1-9]\d{0,15}$/.test(idText) ? Number(idText) : 0
  // The main role's profile holds the role strip and the ranks; with
  // ?funcao= (a lane; anything else is ignored) the card, tiles and form
  // come from that role's profile, which the API answers at any lane.
  const role = roleOfParam(params.get(ROLE_PARAM))
  const [profileState, retry] = useProfile(id)
  const [roleState, retryRole] = useProfile(id, role)

  const players = listState.status === 'ready' ? listState.value.players : undefined
  const summary = players?.find((p) => p.id === id)
  const base = profileState.status === 'ready' ? profileState.value : undefined
  const profile = roleState.status === 'ready' ? roleState.value : undefined
  // While another role loads, the tiles and recent form keep the last
  // role's numbers, dimmed, so nothing below them jumps.
  const [last, setLast] = useState<Profile | undefined>()
  if (profile && profile !== last) setLast(profile)
  const numbers = profile ?? (roleState.status === 'loading' && last?.card.player.id === id ? last : undefined)
  const held = numbers !== undefined && numbers !== profile
  const front: FrontData | undefined = profile ? frontOf(profile) : base ? frontOf(base) : summary
  const slug = base?.slug ?? summary?.slug

  const pageState = (location.state as PageState | null) ?? {}
  const fromList = pageState.fromList === true
  const requested = params.get('de')
  const context: string | undefined =
    requested && players?.some((p) => p.id === id && inList(p, requested)) ? requested : front && homeList(front)
  const walk = context && players ? listPlayers(players, context) : []
  const walkRole = context ? listRole(context)?.position : undefined
  const index = walk.findIndex((p) => p.id === id)
  const prev = index > 0 ? walk[index - 1] : undefined
  const next = index >= 0 ? walk[index + 1] : undefined

  // The page's view (?visao=): the championship when the player has its data
  // (the user, 2026-12-13: "deixar essa aba primeiro no card quando tiver
  // dados") or no Riot account, else ranked; the role block and the card's
  // series switch set it.
  const viewParam = params.get(PAGE_VIEW_PARAM)
  const defaultView: View = front?.status === 'no_riot_account' || profile?.card.axes.league ? 'league' : 'ranked'
  const view: View = VIEWS.find((v) => VIEW_PARAM[v] === viewParam) ?? defaultView

  // A new player starts at the top; the morph waits for the card.
  useLayoutEffect(() => {
    window.scrollTo({ top: 0, behavior: 'instant' })
  }, [id])
  useLayoutEffect(() => {
    if (front) arrived()
  }, [front])

  // A role walk opens each neighbor as its Funções card does — the group's
  // role, in the view that role was measured in — but keeps a role or a
  // view the visitor picked here.
  const pickedView = summary !== undefined && view !== (roleView(summary) ?? defaultView)
  const walkTo = (player: PlayerSummary) =>
    walkRole === undefined
      ? playerPath(player, context)
      : playerPath(player, context, role || walkRole, pickedView ? view : roleView(player))
  const walkKey = walkRole === undefined ? '' : role || walkRole || ''

  // The neighbors' cards are one tap away.
  useEffect(() => {
    if (!profile) return
    if (prev) prefetchProfile(prev.id, walkKey)
    if (next) prefetchProfile(next.id, walkKey)
  }, [profile, prev, next, walkKey])

  // The page's URL with some parameters changed ("" drops one), in place.
  const withParams = (changes: Record<string, string>) => {
    const query = new URLSearchParams(params)
    for (const [name, value] of Object.entries(changes)) {
      if (value) query.set(name, value)
      else query.delete(name)
    }
    const search = query.toString()
    return { pathname: location.pathname, search: search ? `?${search}` : '' }
  }
  const replaceParams = (changes: Record<string, string>) => navigate(withParams(changes), { replace: true, state: location.state })
  const pickView = (v: View) => replaceParams({ [PAGE_VIEW_PARAM]: v === defaultView ? '' : VIEW_PARAM[v] })
  const pickRole = (picked: Role) => replaceParams({ [ROLE_PARAM]: roleParam(picked) })

  // The role strip (docs/players.md, Per-role views): each view's games per
  // role from the main role's card; a ranked role needs minGames, a
  // championship one any game. Without ?funcao=, each view sits at its own
  // main role: its radar series' position.
  const roles = base?.card.roles
  const minAt = (v: View) => (v === 'ranked' ? (base?.minGames ?? 0) : 1)
  const mainRole = (v: View): Lane | null => base?.card.axes[v]?.position ?? (v === 'league' ? (base?.card.overall.position ?? null) : null)
  const roleIn = (v: View): Role | null => role || mainRole(v)
  // A role's games in a view: one lane's, or every lane's for the overall role.
  const gamesIn = (rs: RoleGames[], r: Role | null) => (r === ALL_ROLE ? gamesAll(rs) : gamesAt(rs, r)).games
  const counts: Record<View, number> = {
    ranked: roles ? gamesIn(roles.ranked, roleIn('ranked')) : 0,
    league: roles ? gamesIn(roles.league, roleIn('league')) : 0,
  }
  const positionName = (lane: Role | null) => (lane ? t(`position.${lane}`, { ns: 'translation' }) : '')
  // Why a view does not offer the chosen role: said instead of its numbers.
  // A view with no game at all answers its own status (no Riot account, no
  // games) whatever the role: another role would not help there.
  const unavailableIn = (v: View): string | undefined => {
    if (!role || !roles || roles[v].every((r) => r.games === 0)) return undefined
    const games = gamesIn(roles[v], role)
    if (games >= minAt(v)) return undefined
    const position = positionName(role)
    return games === 0 ? t(`role.none.${v}`, { position }) : t('role.under', { count: games, min: minAt(v), position })
  }
  const unavailable: Partial<Record<View, string>> = { ranked: unavailableIn('ranked'), league: unavailableIn('league') }

  // The details panel: both views, always; it opens on the page's view.
  const asked = params.get(DETAILS_PARAM)
  const detailsView = VIEWS.find((v) => VIEW_PARAM[v] === asked) ?? view
  const detailsOpen = asked !== null && base !== undefined
  // The panel's champion filter: kept while switching views (the panel
  // drops one the new view does not offer), gone with the panel.
  const champion = params.get(CHAMPION_PARAM) ?? ''
  const withDetails = (v: View | null, pick = champion) =>
    withParams({ [DETAILS_PARAM]: v ? VIEW_PARAM[v] : '', [CHAMPION_PARAM]: v ? pick : '' })
  const openDetails = (v: View) => navigate(withDetails(v, ''), { state: { ...pageState, details: true } })
  const pickDetails = (v: View) => navigate(withDetails(v), { replace: true, state: location.state })
  const pickChampion = (pick: string) => navigate(withDetails(detailsView, pick), { replace: true, state: location.state })
  const closeDetails = () => {
    if (pageState.details) navigate(-1)
    else navigate(withDetails(null), { replace: true, state: location.state })
  }

  const go = (player: PlayerSummary | undefined) => {
    if (player) navigate(walkTo(player), { replace: true, state: { fromList: pageState.fromList } })
  }

  // Keyboard ← / →.
  const keys = useRef({ prev, next, go })
  useLayoutEffect(() => {
    keys.current = { prev, next, go }
  })
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (!keysForPage(event)) return
      if (event.key === 'ArrowLeft') keys.current.go(keys.current.prev)
      if (event.key === 'ArrowRight') keys.current.go(keys.current.next)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const touch = useRef<{ x: number; y: number } | null>(null)
  const onTouchStart = (event: TouchEvent) => {
    const p = event.touches[0]
    touch.current = { x: p.clientX, y: p.clientY }
  }
  const onTouchEnd = (event: TouchEvent) => {
    const start = touch.current
    touch.current = null
    const p = event.changedTouches[0]
    if (!start || !p) return
    const dx = p.clientX - start.x
    const dy = p.clientY - start.y
    if (Math.abs(dx) < SWIPE_PX || Math.abs(dx) < 2 * Math.abs(dy)) return
    go(dx < 0 ? next : prev)
  }

  if (!id) return <Navigate to={PLAYERS_PATH} replace />
  // A wrong or missing slug becomes the right one; the list context stays.
  if (slug && idSlug !== `${id}-${slug}`) {
    return <Navigate to={{ pathname: `${PLAYERS_PATH}/${id}-${slug}`, search: location.search }} state={location.state} replace />
  }

  // Without a known list (the player is unknown or still loading), the
  // players page itself.
  const back = () => {
    if (fromList) morph(() => navigate(-1))
    else navigate(context ? listPath(context) : PLAYERS_PATH)
  }
  const listName =
    context === FREE_AGENTS
      ? t('tabs.freeAgents')
      : walkRole !== undefined
        ? positionName(walkRole) || t('roles.none')
        : front?.team?.name
  const backLabel = listName ? t('page.backTo', { list: listName }) : t('page.back')

  // What follows the role (docs/players.md, Per-role views): the strip, the
  // headline tiles, the champion table and recent form.
  const selected = roleIn(view)
  const roleBlock = base && roles && (
    <section className="player-details__block player-role" aria-labelledby="details-role">
      <div className="player-role__head">
        <h2 className="player-details__title" id="details-role">
          {t('role.title')}
        </h2>
        <ViewSwitch view={view} counts={counts} onView={pickView} />
      </div>
      <RoleStrip view={view} roles={roles[view]} min={minAt(view)} selected={selected} onSelect={pickRole} />
      {unavailable[view] && <p className="player-role__note">{unavailable[view]}</p>}
    </section>
  )
  const tiles = !unavailable[view] && numbers?.card.headlines?.[view]
  // Without ?funcao= the role's profile is the main one, whose failure the
  // details column already shows.
  const tilesBlock =
    role && roleState.status === 'error' ? (
      <ErrorState code={roleState.code} retry={retryRole} />
    ) : (
      tiles &&
      tiles.length > 0 && (
        <section className="player-details__block" aria-labelledby="details-tiles" aria-busy={held || undefined}>
          <h2 className="player-details__title" id="details-tiles">
            {t(`tile.title.${view}`, { position: positionName(numbers.card.axes[view]?.position ?? selected) })}
          </h2>
          <HeadlineTiles tiles={tiles} view={view} />
        </section>
      )
    )
  const tableShown = base !== undefined && !unavailable[view] && (view === 'league' || base.card.status !== 'no_riot_account')
  const roleData = (
    <>
      {tableShown && (
        <ChampionTableBlock
          key={`${view}:${role}`}
          playerId={id}
          view={view}
          role={role}
          title={selected === ALL_ROLE ? t(`championTable.titleAll.${view}`) : t(`championTable.title.${view}`, { position: positionName(selected) })}
          link={(c) => ({ to: withDetails(view, c), state: { ...pageState, details: true } })}
        />
      )}
      {view === 'ranked' && !unavailable.ranked && tableShown && base.card.status !== 'no_riot_account' && (
        <MatchupsBlock key={`matchups:${role}`} playerId={id} role={role} position={positionName(selected)} />
      )}
      {view === 'ranked' && !unavailable.ranked && numbers?.card.form && (
        <RecentForm form={numbers.card.form} position={positionName(selected)} busy={held} />
      )}
      {view === 'ranked' && !unavailable.ranked && numbers?.card.byLength && (
        <LengthTable byLength={numbers.card.byLength} games={numbers.card.form?.games ?? 0} position={positionName(selected)} busy={held} />
      )}
    </>
  )

  let body
  if (!front && profileState.status === 'error') {
    body =
      profileState.code === 'player_not_found' ? (
        <div className="status-screen">
          <p role="alert">{t('errors.player_not_found')}</p>
          <Link className="btn btn--primary" to={PLAYERS_PATH}>
            {t('page.allPlayers')}
          </Link>
        </div>
      ) : (
        <ErrorState code={profileState.code} retry={retry} />
      )
  } else if (!front) {
    body = (
      <div className="player-layout" aria-busy="true">
        <div className="player-layout__stage">
          <div className="player-card player-card--skeleton skeleton" aria-hidden="true" />
        </div>
        <p className="sr-only" role="status">
          {t('state.loading', { ns: 'translation' })}
        </p>
      </div>
    )
  } else {
    body = (
      <div className="player-layout">
        <div className="player-layout__stage" onTouchStart={onTouchStart} onTouchEnd={onTouchEnd}>
          <PlayerCard
            key={front.id}
            front={front}
            profile={profile}
            onDetails={openDetails}
            view={view}
            onView={pickView}
            role={role}
          />
          {walk.length > 1 && index >= 0 && (
            <nav className="player-pager" aria-label={t('page.pager', { list: listName })}>
              <button
                type="button"
                className="btn btn--ghost player-pager__prev"
                disabled={!prev}
                aria-label={prev ? t('page.prevLabel', { name: prev.nickname }) : t('page.prev')}
                onClick={() => go(prev)}
              >
                <Icon name="chevron-left" />
                <span className="player-pager__label">{prev?.nickname ?? t('page.prev')}</span>
              </button>
              <span className="player-pager__count">
                {t('page.count', { index: index + 1, total: walk.length })}
              </span>
              <button
                type="button"
                className="btn btn--ghost player-pager__next"
                disabled={!next}
                aria-label={next ? t('page.nextLabel', { name: next.nickname }) : t('page.next')}
                onClick={() => go(next)}
              >
                <span className="player-pager__label">{next?.nickname ?? t('page.next')}</span>
                <Icon name="chevron-right" />
              </button>
            </nav>
          )}
        </div>
        <Details
          key={front.id}
          front={front}
          base={base}
          profile={profile}
          claimable={summary !== undefined && !summary.linked}
          error={profileState.status === 'error' ? profileState.code : undefined}
          retry={retry}
          onDetails={base ? () => openDetails(view) : undefined}
          roleBlock={roleBlock}
          tiles={tilesBlock}
          roleData={roleData}
          view={view}
        />
        {/* Outside the stage: a swipe inside the panel never changes player. */}
        <DetailsPanel
          playerId={front.id}
          nickname={front.nickname}
          open={detailsOpen}
          view={detailsView}
          counts={counts}
          onView={pickDetails}
          role={role}
          unavailable={unavailable}
          champion={champion}
          onChampion={pickChampion}
          onClose={closeDetails}
        />
      </div>
    )
  }

  return (
    <>
      <Nav />
      <main className="container player-page">
        <div className="player-page__bar">
          <button type="button" className="btn btn--ghost btn--sm" aria-label={backLabel} onClick={back}>
            <Icon name="chevron-left" />
            <span className="hide-below-md">{backLabel}</span>
            <span className="hide-md-up">{listName ?? t('page.back')}</span>
          </button>
          {front && <CopyLink path={`${PLAYERS_PATH}/${id}-${slug}`} />}
        </div>
        {body}
      </main>
      <Footer />
    </>
  )
}

type CopyState = 'idle' | 'copied' | 'failed'

function CopyLink({ path }: { path: string }) {
  const { t } = useTranslation('players')
  const [state, setState] = useState<CopyState>('idle')
  useEffect(() => {
    if (state === 'idle') return
    const timer = setTimeout(() => setState('idle'), 2500)
    return () => clearTimeout(timer)
  }, [state])

  const copy = () => {
    const url = new URL(path, window.location.origin).href
    ;(navigator.clipboard?.writeText(url) ?? Promise.reject(new Error('no clipboard'))).then(
      () => setState('copied'),
      () => setState('failed'),
    )
  }
  // The button says what happened; the status line reads it out.
  const done = state === 'copied' ? t('page.copied') : state === 'failed' ? t('page.copyFailed') : ''
  return (
    <>
      <button type="button" className="btn btn--ghost btn--sm player-page__copy" onClick={copy}>
        {done || t('page.copy')}
      </button>
      <span className="sr-only" role="status">
        {done}
      </span>
    </>
  )
}

interface DetailsProps {
  front: FrontData
  base?: Profile // the main role's: ranks and the data note
  profile?: Profile // the page role's: highlights
  claimable: boolean // on the season's list (a team or the free agent board), and no Discord user has claimed them yet
  error?: ErrorCode // the profile failed to load
  retry: () => void
  onDetails?: () => void // opens "Mais detalhes"; undefined while there is nothing to show
  roleBlock: ReactNode // the role strip, under the name
  tiles: ReactNode // the role's headline tiles, under the Nota
  roleData: ReactNode // the champion table and recent form, under the ranks
  view: View // the championship view hides every ranked-only block (the user, 2026-12-06)
}

// Beside the card: team, the role strip, the Nota Rakuzan, the role's
// tiles, ranks, the champion table, recent form, highlights and the data
// note.
function Details({ front, base, profile, claimable, error, retry, onDetails, roleBlock, tiles, roleData, view }: DetailsProps) {
  const { t, i18n } = useTranslation(['players', 'translation'])
  const positionName = positionKey(front)
  const president = base?.president
  const card = base?.card
  const day = (iso: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' }).format(new Date(iso))

  // The championship view keeps only what the championship games say:
  // no ranks, ranked records, teammates, ranked highlights or the ranked
  // data note.
  const ranked = view === 'ranked'
  const highlights = ((profile ?? base)?.card.highlights ?? []).filter((h) => ranked || (h.kind === 'axis' && h.view === 'league'))
  const record = (rank: Rank) =>
    t('details.record', {
      wins: formatNumber(rank.wins, i18n.language),
      losses: formatNumber(rank.losses, i18n.language),
      rate: formatNumber(rank.wins / Math.max(rank.wins + rank.losses, 1), i18n.language, {
        style: 'percent',
        maximumFractionDigits: 1,
      }),
    })

  return (
    <div className="player-details">
      <header className="player-details__head">
        <h1 className="player-details__name">{front.nickname}</h1>
        {front.riotId && <p className="player-details__riot">{front.riotId}</p>}
        <div className="player-details__team">
          {front.team ? <TeamLink team={front.team} /> : <span className="chip chip--accent">{t('details.freeAgent')}</span>}
          {positionName && <span className="chip">{t(positionName, { ns: 'translation' })}</span>}
          {president && <span className="chip chip--gold">{t('details.president')}</span>}
        </div>
      </header>

      {roleBlock}

      <OverallBlock overall={front.overall} />

      {tiles}

      {onDetails && (
        <p className="player-details__actions">
          <button type="button" className="btn btn--primary btn--sm" aria-haspopup="dialog" onClick={onDetails}>
            {t('card.details')}
          </button>
        </p>
      )}

      {front.status === 'no_riot_account' ? (
        <>
          <p className="player-details__note">{front.riotId ? t('details.notCollected') : t('details.noRiotId')}</p>
          {roleData}
        </>
      ) : error ? (
        <ErrorState code={error} retry={retry} />
      ) : !base || !card ? (
        <div className="player-details__loading skeleton" aria-hidden="true" />
      ) : (
        <>
          {ranked && (
          <section className="player-details__block" aria-labelledby="details-ranked">
            <h2 className="player-details__title" id="details-ranked">
              {t('details.ranked')}
            </h2>
            <dl className="player-ranks">
              {(['solo', 'flex'] as const).map((queue) => {
                const rank = base.ranks[queue]
                return (
                  <div key={queue} className="player-ranks__row">
                    <dt>{t(`queue.${queue}`)}</dt>
                    <dd>
                      <span className="player-ranks__rank">{rank ? rankLabel(t, rank) : t('rank.unranked')}</span>
                      {rank && <span className="player-ranks__record">{record(rank)}</span>}
                    </dd>
                  </div>
                )
              })}
            </dl>
            <p className="player-details__note">{t('details.rankedNote')}</p>
          </section>
          )}

          {ranked && <PlayerRecordsBlock id={front.id} linked={card.status !== 'no_riot_account'} />}

          {ranked && <TogetherBlock id={front.id} />}

          {roleData}

          {highlights.length > 0 && (
            <section className="player-details__block" aria-labelledby="details-highlights">
              <h2 className="player-details__title" id="details-highlights">
                {t('details.highlights')}
              </h2>
              <Highlights highlights={highlights} />
            </section>
          )}

          {ranked && (
          <p className="player-details__note">
            {card.queue && base.firstGame
              ? (base.pending ?? 0) > 0
                ? t('details.collecting', { count: card.games, queue: t(`queue.${card.queue}`), from: day(base.firstGame), pending: base.pending })
                : t('details.games', { count: card.games, queue: t(`queue.${card.queue}`), from: day(base.firstGame) })
              : t('details.noGames')}
            {card.queue === 'flex' && card.status === 'ok' && <> {t('details.flexFallback', { min: base.minGames })}</>}
            {card.axes.ranked && <> {t('details.reference', { version: card.axes.benchmark })}</>}
            {card.status === 'not_enough_data' && <> {t('details.notEnough', { min: base.minGames })}</>}
          </p>
          )}
        </>
      )}

      {claimable && (
        <p className="player-details__claim">
          <span className="player-details__claim-question">{t('details.claimQuestion')}</span>
          <span className="player-details__claim-note">{t('details.claimNote')}</span>
          <Link className="btn btn--primary" to={flowLink('claim', front.id)}>
            {t('details.claim')}
          </Link>
        </p>
      )}
    </div>
  )
}

// The Nota Rakuzan in words beside the card: the value (or "–"), where it
// stands, and the caption that it is the league's, not Riot's.
function OverallBlock({ overall }: { overall: Overall }) {
  const { t } = useTranslation('players')
  const status = useOverallText(overall)
  const label = t('overall.label')
  return (
    <section className="player-details__block" aria-labelledby="details-overall">
      <h2 className="player-details__title" id="details-overall">
        {label}
        <InfoTip label={label}>{t('overall.tip')}</InfoTip>
      </h2>
      <div className="overall-line" data-waiting={overall.value === null || undefined}>
        <span className="overall-line__value">{overall.value ?? t('overall.none')}</span>
        <span className="overall-line__text">{status}</span>
      </div>
      <p className="player-details__note">{t('overall.caption')}</p>
    </section>
  )
}
