import { useTranslation } from 'react-i18next'
import { Hero } from './Hero'
import { Section } from './Section'
import { StandingsHead } from './StandingsTable'

const TEAMS = 6
const ROUND_SERIES = 3

// The home page while the season loads (design-manual → Skeleton): the real
// layout, with blocks where data goes (titles and column names show as
// they are). Screen readers hear one status line.
export function SeasonSkeleton() {
  const { t } = useTranslation()
  const tag = <span className="skeleton skeleton--tag" />

  return (
    <>
      <Hero />
      <main className="container" aria-busy="true">
        <p className="sr-only" role="status">
          {t('state.loading')}
        </p>
        <Section id="standings" title={t('standings.title')} sub={t('standings.sub')}>
          <div className="card" aria-hidden="true">
            <table className="table">
              <StandingsHead />
              <tbody>
                {Array.from({ length: TEAMS }, (_, row) => (
                  <tr key={row}>
                    <td>
                      <span className="skeleton skeleton--digit" />
                    </td>
                    <td className="table__start">
                      <span className="standings__team-cell">
                        {tag}
                        <span className="hide-below-md">
                          <span className="skeleton skeleton--name" />
                        </span>
                      </span>
                    </td>
                    {['hide-below-md', '', '', '', ''].map((hide, cell) => (
                      <td key={cell} className={hide || undefined}>
                        <span className="skeleton skeleton--digit" />
                      </td>
                    ))}
                    <td>
                      <span className="skeleton skeleton--chip" />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Section>
        <Section id="schedule" title={t('schedule.title')} sub={t('schedule.sub')}>
          <div className="stage" aria-hidden="true">
            <span className="skeleton skeleton--title" />
            <span className="skeleton stage__info" />
            {Array.from({ length: ROUND_SERIES }, (_, i) => (
              <div key={i} className="skeleton-series">
                <span className="series__team">
                  {tag}
                  <span className="skeleton skeleton--name" />
                </span>
                <span className="series__center">
                  <span className="skeleton skeleton--digit" />
                </span>
                <span className="series__team series__team--b">
                  {tag}
                  <span className="skeleton skeleton--name" />
                </span>
                <span className="series__meta">
                  <span className="skeleton skeleton--chip" />
                </span>
              </div>
            ))}
          </div>
        </Section>
      </main>
    </>
  )
}
