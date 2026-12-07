import { lazy, Suspense, useLayoutEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, Route, Routes, useLocation } from 'react-router'
import { type Season, useSeason } from './api'
import { SeasonCalendar } from './components/Calendar'
import { Footer } from './components/Footer'
import { Hero } from './components/Hero'
import { Nav } from './components/Nav'
import { Playoffs } from './components/Playoffs'
import { Rules } from './components/Rules'
import { Schedule } from './components/Schedule'
import { Section } from './components/Section'
import { JoinTour } from './join/JoinTour'
import { SeasonSkeleton } from './components/Skeleton'
import { StandingsTable } from './components/StandingsTable'
import { Teams } from './components/Teams'
import { ADMIN_PATH, ARENA_PATH, GAMES_PATH, JOIN_PATH, PLAYERS_PATH, PRESIDENT_PATH, TAVERN_PATH } from './routes'

// Loaded on demand: each area stays out of the home page's bundle.
const Tavern = lazy(() => import('./tavern/Tavern'))
const ArenaPage = lazy(() => import('./arena/ArenaPage'))
const PlayersPage = lazy(() => import('./players/PlayersPage'))
const PlayerPage = lazy(() => import('./players/PlayerPage'))
const AdminPage = lazy(() => import('./admin/AdminPage'))
const PresidentPage = lazy(() => import('./admin/PresidentPage'))
const JoinPage = lazy(() => import('./join/JoinPage'))
const GamePage = lazy(() => import('./games/GamePage'))

const LAZY_ROUTES = [
  { path: TAVERN_PATH, Page: Tavern },
  { path: ARENA_PATH, Page: ArenaPage },
  { path: PLAYERS_PATH, Page: PlayersPage },
  { path: `${PLAYERS_PATH}/:idSlug`, Page: PlayerPage },
  { path: ADMIN_PATH, Page: AdminPage },
  { path: PRESIDENT_PATH, Page: PresidentPage },
  { path: JOIN_PATH, Page: JoinPage },
  { path: `${GAMES_PATH}/:seriesId`, Page: GamePage },
]

export function App() {
  return (
    <Routes>
      <Route path="/" element={<Home />} />
      {LAZY_ROUTES.map(({ path, Page }) => (
        <Route
          key={path}
          path={path}
          element={
            <Suspense>
              <Page />
            </Suspense>
          }
        />
      ))}
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

function Home() {
  const { t } = useTranslation()
  const [state, retry] = useSeason()

  return (
    <>
      <Nav />
      {state.status === 'ready' ? (
        <SeasonPage season={state.season} />
      ) : state.status === 'loading' ? (
        <SeasonSkeleton />
      ) : (
        <main className="container status-screen">
          <p role="alert">{t(`errors.${state.code}`)}</p>
          <button className="btn btn--primary" type="button" onClick={retry}>
            {t('state.retry')}
          </button>
        </main>
      )}
      <Footer />
    </>
  )
}

function SeasonPage({ season }: { season: Season }) {
  const { t } = useTranslation()
  const teams = useMemo(() => new Map(season.teams.map((team) => [team.id, team])), [season.teams])
  const location = useLocation()

  // Nav links point at sections ("/#calendar"), also from other pages: once
  // the sections exist, scroll to the one named.
  useLayoutEffect(() => {
    if (location.hash) document.getElementById(decodeURIComponent(location.hash.slice(1)))?.scrollIntoView()
  }, [location.key, location.hash])

  return (
    <>
      <Hero season={season} />
      <main className="container">
        <Section id="standings" title={t('standings.title')} sub={t('standings.sub')}>
          <StandingsTable season={season} teams={teams} />
        </Section>
        <Section id="schedule" title={t('schedule.title')} sub={t('schedule.sub')}>
          <Schedule season={season} teams={teams} />
        </Section>
        <Section id="calendar" title={t('calendar.title')} sub={t('calendar.sub')}>
          <SeasonCalendar season={season} />
        </Section>
        <Section id="playoffs" title={t('playoffs.title')} sub={t('playoffs.sub')}>
          <Playoffs season={season} teams={teams} />
        </Section>
        <Section id="teams" title={t('teams.title')} sub={t('teams.sub')}>
          <Teams teams={season.teams} />
        </Section>
        <Section id="join" title={t('join.title')} sub={t('join.sub')}>
          <JoinTour titled={false} cta />
        </Section>
        <Section id="rules" title={t('rules.title')} sub={t('rules.sub')}>
          <Rules season={season} />
        </Section>
      </main>
    </>
  )
}
