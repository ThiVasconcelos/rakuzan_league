import { lazy, Suspense, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, Route, Routes } from 'react-router'
import { type Season, useSeason } from './api'
import { Hero } from './components/Hero'
import { Nav } from './components/Nav'
import { Playoffs } from './components/Playoffs'
import { Rules } from './components/Rules'
import { Schedule } from './components/Schedule'
import { Section } from './components/Section'
import { StandingsTable } from './components/StandingsTable'
import { Teams } from './components/Teams'
import { TAVERN_PATH } from './routes'

// Loaded on demand: the 3D scene stays out of the main bundle.
const Tavern = lazy(() => import('./tavern/Tavern'))

export function App() {
  return (
    <Routes>
      <Route path="/" element={<Home />} />
      <Route
        path={TAVERN_PATH}
        element={
          <Suspense>
            <Tavern />
          </Suspense>
        }
      />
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
      ) : (
        <main className="container status-screen">
          {state.status === 'loading' ? (
            <p role="status">{t('state.loading')}</p>
          ) : (
            <>
              <p role="alert">{t(`errors.${state.code}`)}</p>
              <button className="btn btn--primary" type="button" onClick={retry}>
                {t('state.retry')}
              </button>
            </>
          )}
        </main>
      )}
      <footer className="footer container">
        <p>{t('footer.legal')}</p>
      </footer>
    </>
  )
}

function SeasonPage({ season }: { season: Season }) {
  const { t } = useTranslation()
  const teams = useMemo(() => new Map(season.teams.map((team) => [team.id, team])), [season.teams])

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
        <Section id="playoffs" title={t('playoffs.title')} sub={t('playoffs.sub')}>
          <Playoffs season={season} teams={teams} />
        </Section>
        <Section id="teams" title={t('teams.title')} sub={t('teams.sub')}>
          <Teams teams={season.teams} />
        </Section>
        <Section id="rules" title={t('rules.title')} sub={t('rules.sub')}>
          <Rules season={season} />
        </Section>
      </main>
    </>
  )
}
