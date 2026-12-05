import { type MouseEvent, useEffect, useLayoutEffect, useMemo, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigate, useNavigationType, useSearchParams } from 'react-router'
import { Footer } from '../components/Footer'
import { Nav } from '../components/Nav'
import { PathTile } from '../join/PathTile'
import { teamStyle } from '../season'
import { byTeam, matching, usePlayers } from './api'
import { FREE_AGENTS, TAB_PARAM, teamKey } from './card'
import { ErrorState } from './ErrorState'
import { MiniCard } from './MiniCard'
import { arrived, listScroll, morph } from './transition'
import './players.css'

// The search is in the URL too, so Back restores it.
const SEARCH_PARAM = 'busca'

// The players list (docs/players.md): teams and free agents, each player a
// mini card that opens their page.
export default function PlayersPage() {
  const { t } = useTranslation('players')
  const [params, setParams] = useSearchParams()
  const [state, retry] = usePlayers()
  const location = useLocation()
  const navigationType = useNavigationType()
  const navigate = useNavigate()

  const freeAgentsTab = params.get(TAB_PARAM) === FREE_AGENTS
  const query = params.get(SEARCH_PARAM) ?? ''
  const list = state.status === 'ready' ? state.value : undefined
  const players = list?.players
  const found = useMemo(() => matching(players ?? [], query), [players, query])
  const groups = useMemo(() => byTeam(list?.teams ?? [], found, query.trim() !== ''), [list, found, query])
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

  const open = (event: MouseEvent<HTMLAnchorElement>, to: string) => {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    listScroll.set(location.key, window.scrollY)
    morph(() => navigate(to, { state: { fromList: true } }))
  }

  const tabs = (
    <div className="segmented" role="group" aria-label={t('tabs.label')}>
      <button
        type="button"
        className="segmented__option"
        aria-pressed={!freeAgentsTab}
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
    </div>
  )

  let content
  if (state.status === 'error') {
    content = <ErrorState code={state.code} retry={retry} />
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
              <MiniCard player={p} from={FREE_AGENTS} onOpen={open} />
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
            <Link key={team.id} className="tag" style={teamStyle(team)} to={{ search: location.search, hash: teamKey(team) }}>
              <span aria-hidden="true">{team.tag}</span>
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
                <span className="tag tag--lg" style={teamStyle(team)} aria-hidden="true">
                  {team.tag}
                </span>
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
                      <MiniCard player={p} from={teamKey(team)} onOpen={open} />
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
        <div className="players-toolbar">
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
        </div>
        {content}
      </main>
      <Footer />
    </>
  )
}
