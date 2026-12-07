import { type MouseEvent, useEffect, useLayoutEffect, useMemo, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigate, useNavigationType, useSearchParams } from 'react-router'
import { Footer } from '../components/Footer'
import { Nav } from '../components/Nav'
import { TeamTag } from '../components/TeamTag'
import { PathTile } from '../join/PathTile'
import { teamStyle } from '../season'
import { byRole, byTeam, matching, type PlayerSummary, type RoleGroup, type RoleSort, usePlayers } from './api'
import {
  FREE_AGENTS,
  playerPath,
  LEAGUE_TAB,
  RECORDS_TAB,
  ROLE_PARAM,
  roleOfParam,
  roleParam,
  ROLES_TAB,
  roleAnchor,
  roleList,
  roleView,
  SORT_OVERALL,
  SORT_PARAM,
  TAB_PARAM,
  teamKey,
} from './card'
import { ErrorState } from './ErrorState'
import { MiniCard } from './MiniCard'
import { ChampionshipTab } from './Championship'
import { Compare, COMPARE_PARAM, COMPARE_VIEW_PARAM } from './Compare'
import { LeagueRecordsTab } from './Records'
import { RoleIcon } from './RoleIcon'
import { arrived, listScroll, morph } from './transition'
import './players.css'

// The search is in the URL too, so Back restores it.
const SEARCH_PARAM = 'busca'

// A role mini card opens the player's page on that role, in the view the
// role was measured in (docs/players.md, Per-role views); previous / next
// there walk the group in the order shown.
const rolePath = (p: PlayerSummary, sort: RoleSort) => playerPath(p, roleList(p.role.position, sort), p.role.position, roleView(p))

// The players list (docs/players.md): teams, free agents and roles, each
// player a mini card that opens their page.
export default function PlayersPage() {
  const { t } = useTranslation('players')
  const [params, setParams] = useSearchParams()
  const [state, retry] = usePlayers()
  const location = useLocation()
  const navigationType = useNavigationType()
  const navigate = useNavigate()

  const tab = params.get(TAB_PARAM)
  const freeAgentsTab = tab === FREE_AGENTS
  const rolesTab = tab === ROLES_TAB
  const recordsTab = tab === RECORDS_TAB
  const leagueTab = tab === LEAGUE_TAB
  const byOverall = params.get(SORT_PARAM) === SORT_OVERALL
  const sort: RoleSort = byOverall ? 'overall' : 'name'
  const query = params.get(SEARCH_PARAM) ?? ''
  // The comparison (Compare.tsx): open while the param is there, even empty.
  const comparing = params.has(COMPARE_PARAM)
  const [compareA, compareB] = (params.get(COMPARE_PARAM) ?? '').split(',').map((v) => (/^\d+$/.test(v) ? Number(v) : null))
  const compareView = params.get(COMPARE_VIEW_PARAM) === 'campeonato' ? 'league' : 'ranked'
  const compareRole = comparing ? roleOfParam(params.get(ROLE_PARAM)) : ''
  const list = state.status === 'ready' ? state.value : undefined
  const players = list?.players
  const found = useMemo(() => matching(players ?? [], query), [players, query])
  const groups = useMemo(() => byTeam(list?.teams ?? [], found, query.trim() !== ''), [list, found, query])
  const roles = useMemo(() => byRole(found, sort, query.trim() !== ''), [found, sort, query])
  const freeAgents = found.filter((p) => !p.team)
  const rostered = found.length - freeAgents.length

  // The player page is the likely next stop: load its code now.
  useEffect(() => {
    void import('./PlayerPage')
  }, [])

  // Back returns to where this visit of the list was; a team anchor scrolls
  // to its group; a new visit starts at the top. Once per history entry: a
  // refreshed list never moves the page again.
  const placed = useRef<string | undefined>(undefined)
  useLayoutEffect(() => {
    if (!players || placed.current === location.key) return
    placed.current = location.key
    const saved = listScroll.get(location.key)
    if (saved !== undefined) window.scrollTo({ top: saved, behavior: 'instant' })
    else if (location.hash) document.getElementById(decodeURIComponent(location.hash.slice(1)))?.scrollIntoView()
    else if (navigationType === 'PUSH') window.scrollTo({ top: 0, behavior: 'instant' })
    arrived()
  }, [players, location.key, location.hash, navigationType])

  const setParam = (name: string, value: string, replace: boolean) => {
    const next = new URLSearchParams(params)
    if (value) next.set(name, value)
    else next.delete(name)
    setParams(next, { replace })
  }

  // One side at a time, from the latest URL: two quick picks must not
  // undo each other.
  const pickCompare = (side: 'a' | 'b' | 'open', id: number | null) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        const [a = '', b = ''] = (prev.get(COMPARE_PARAM) ?? '').split(',')
        const v = id === null ? '' : String(id)
        next.set(COMPARE_PARAM, side === 'open' ? ',' : side === 'a' ? `${v},${b}` : `${a},${v}`)
        return next
      },
      { replace: comparing },
    )
  const closeCompare = () => {
    const next = new URLSearchParams(params)
    next.delete(COMPARE_PARAM)
    next.delete(COMPARE_VIEW_PARAM)
    next.delete(ROLE_PARAM)
    setParams(next)
  }

  const open = (event: MouseEvent<HTMLAnchorElement>, to: string) => {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    listScroll.set(location.key, window.scrollY)
    morph(() => navigate(to, { state: { fromList: true } }))
  }

  const tabs = (
    <div className="segmented segmented--row" role="group" aria-label={t('tabs.label')}>
      <button
        type="button"
        className="segmented__option"
        aria-pressed={!freeAgentsTab && !rolesTab && !recordsTab && !leagueTab}
        onClick={() => setParam(TAB_PARAM, '', false)}
      >
        {t('tabs.teams')}
        {players && <span className="segmented__count">{rostered}</span>}
      </button>
      <button
        type="button"
        className="segmented__option"
        aria-pressed={freeAgentsTab}
        onClick={() => setParam(TAB_PARAM, FREE_AGENTS, false)}
      >
        {t('tabs.freeAgents')}
        {players && <span className="segmented__count">{freeAgents.length}</span>}
      </button>
      <button
        type="button"
        className="segmented__option"
        aria-pressed={rolesTab}
        onClick={() => setParam(TAB_PARAM, ROLES_TAB, false)}
      >
        {t('tabs.roles')}
        {players && <span className="segmented__count">{found.length}</span>}
      </button>
      <button type="button" className="segmented__option" aria-pressed={recordsTab} onClick={() => setParam(TAB_PARAM, RECORDS_TAB, false)}>
        {t('tabs.records')}
      </button>
      <button type="button" className="segmented__option" aria-pressed={leagueTab} onClick={() => setParam(TAB_PARAM, LEAGUE_TAB, false)}>
        {t('tabs.championship')}
      </button>
    </div>
  )

  let content
  if (state.status === 'error') {
    content = <ErrorState code={state.code} retry={retry} />
  } else if (comparing && list) {
    content = (
      <Compare
        list={list}
        a={compareA ?? null}
        b={compareB ?? null}
        view={compareView}
        role={compareRole}
        onPick={pickCompare}
        onView={(v) => setParam(COMPARE_VIEW_PARAM, v === 'league' ? 'campeonato' : '', true)}
        onRole={(r) => setParam(ROLE_PARAM, r ? roleParam(r) : '', true)}
        onClose={closeCompare}
      />
    )
  } else if (!players) {
    content = (
      <ul className="players-grid" aria-busy="true">
        {Array.from({ length: 6 }, (_, i) => (
          <li key={i} className="mini-card mini-card--skeleton skeleton" aria-hidden="true" />
        ))}
        <li className="sr-only" role="status">
          {t('state.loading', { ns: 'translation' })}
        </li>
      </ul>
    )
  } else if (recordsTab) {
    content = <LeagueRecordsTab />
  } else if (leagueTab) {
    content = <ChampionshipTab />
  } else if (rolesTab) {
    content =
      roles.length === 0 ? (
        <p className="players-empty">{t('search.empty', { query })}</p>
      ) : (
        <RoleGroups groups={roles} sort={sort} onOpen={open} />
      )
  } else if (freeAgentsTab) {
    content = (
      <>
        <ul className="players-grid">
          <li>
            <PathTile path="freeAgent" />
          </li>
          <li>
            <PathTile path="team" />
          </li>
          {freeAgents.map((p) => (
            <li key={p.id}>
              <MiniCard player={p} to={playerPath(p, FREE_AGENTS)} onOpen={open} />
            </li>
          ))}
        </ul>
        {freeAgents.length === 0 && (
          <p className="players-empty">{query ? t('search.empty', { query }) : t('freeAgents.empty')}</p>
        )}
      </>
    )
  } else if (groups.length === 0) {
    content = <p className="players-empty">{query.trim() ? t('search.empty', { query }) : t('group.none')}</p>
  } else {
    content = (
      <>
        <nav className="players-jump" aria-label={t('jump.label')}>
          {groups.map(({ team }) => (
            <Link key={team.id} className="team-link" to={{ search: location.search, hash: teamKey(team) }}>
              <TeamTag team={team} />
              <span className="sr-only">{team.name}</span>
            </Link>
          ))}
        </nav>
        {groups.map(({ team, players: members }) => {
          const president = members.find((p) => p.president)
          return (
            <section
              key={team.id}
              id={teamKey(team)}
              className="players-group"
              style={teamStyle(team)}
              aria-labelledby={`team-${team.id}`}
            >
              <header className="players-group__head">
                <TeamTag team={team} size="lg" />
                <div>
                  <h2 className="players-group__title" id={`team-${team.id}`}>
                    {team.name}
                  </h2>
                  {members.length > 0 && (
                    <p className="players-group__meta">
                      {president
                        ? t('group.withPresident', { count: members.length, president: president.nickname })
                        : t('group.count', { count: members.length })}
                    </p>
                  )}
                </div>
              </header>
              {members.length > 0 ? (
                <ul className="players-grid">
                  {members.map((p) => (
                    <li key={p.id}>
                      <MiniCard player={p} to={playerPath(p, teamKey(team))} onOpen={open} />
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="players-empty">{t('group.empty')}</p>
              )}
            </section>
          )
        })}
      </>
    )
  }

  return (
    <>
      <Nav />
      <main className="container players-page">
        <header className="players-page__head">
          <h1 className="section__title">{t('title')}</h1>
          <p className="section__sub">{t('sub')}</p>
        </header>
        {!comparing && (
          <button type="button" className="compare-cta" onClick={() => pickCompare('open', null)}>
            <span className="compare-cta__cards" aria-hidden="true">
              <span />
              <span />
            </span>
            <span className="compare-cta__text">
              <strong>{t('compare.cta')}</strong>
              <span>{t('compare.ctaSub')}</span>
            </span>
            <span className="compare-cta__go" aria-hidden="true">
              VS
            </span>
          </button>
        )}
        <div className="players-toolbar" hidden={comparing}>
          {tabs}
          <label className="field players-toolbar__search">
            <span className="field__label">{t('search.label')}</span>
            <input
              className="input"
              type="search"
              value={query}
              placeholder={t('search.placeholder')}
              autoComplete="off"
              onChange={(event) => setParam(SEARCH_PARAM, event.target.value, true)}
            />
          </label>
          {rolesTab && (
            <div className="segmented" role="group" aria-label={t('sort.label')}>
              <button type="button" className="segmented__option" aria-pressed={!byOverall} onClick={() => setParam(SORT_PARAM, '', true)}>
                {t('sort.name')}
              </button>
              <button
                type="button"
                className="segmented__option"
                aria-pressed={byOverall}
                onClick={() => setParam(SORT_PARAM, SORT_OVERALL, true)}
              >
                {t('overall.label')}
              </button>
            </div>
          )}
        </div>
        {content}
      </main>
      <Footer />
    </>
  )
}

// The Funções tab (design-manual → Role views): role links, then one group
// per role in fixed order and "no role yet" last; a role with no player
// keeps its group and anchor.
interface RoleGroupsProps {
  groups: RoleGroup[]
  sort: RoleSort
  onOpen: (event: MouseEvent<HTMLAnchorElement>, to: string) => void
}

function RoleGroups({ groups, sort, onOpen }: RoleGroupsProps) {
  const { t } = useTranslation(['players', 'translation'])
  const location = useLocation()
  const name = (position: RoleGroup['position']) => (position ? t(`position.${position}`, { ns: 'translation' }) : t('roles.none'))
  return (
    <>
      <nav className="players-jump" aria-label={t('roles.jump')}>
        {groups.map(({ position }) => (
          <Link key={roleAnchor(position)} className="btn btn--ghost btn--sm" to={{ search: location.search, hash: roleAnchor(position) }}>
            {position && <RoleIcon role={position} />}
            {name(position)}
          </Link>
        ))}
      </nav>
      {groups.map(({ position, players }) => (
        <section
          key={roleAnchor(position)}
          id={roleAnchor(position)}
          className="players-group players-group--role"
          aria-labelledby={`role-${roleAnchor(position)}`}
        >
          <header className="players-group__head">
            {position && (
              <span className="role-mark role-mark--lg" aria-hidden="true">
                <RoleIcon role={position} />
              </span>
            )}
            <div>
              <h2 className="players-group__title" id={`role-${roleAnchor(position)}`}>
                {name(position)}
              </h2>
              <p className="players-group__meta">{t('group.count', { count: players.length })}</p>
            </div>
          </header>
          {players.length > 0 ? (
            <ul className="players-grid">
              {players.map((p) => (
                <li key={p.id}>
                  <MiniCard player={p} to={rolePath(p, sort)} onOpen={onOpen} byRole />
                </li>
              ))}
            </ul>
          ) : (
            <p className="players-empty">{t('roles.empty')}</p>
          )}
        </section>
      ))}
    </>
  )
}
