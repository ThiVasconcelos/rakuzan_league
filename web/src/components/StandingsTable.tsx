import { useTranslation } from 'react-i18next'
import type { Qualification, Season, Team } from '../api'
import { formatSigned } from '../format'
import { TeamTag } from './TeamTag'

// Chip mapping: design-manual/README.md → Chip.
const QUALIFICATION_CHIP: Record<Qualification, string> = {
  final: 'chip chip--gold',
  semifinal: 'chip chip--accent',
  eliminated: 'chip',
}

export function StandingsTable({ season, teams }: { season: Season; teams: Map<number, Team> }) {
  const { t, i18n } = useTranslation()
  // Before any result every team is level; a qualification would be noise.
  const started = season.progress.closed > 0

  return (
    <div className="card">
      <table className="table">
        <caption className="sr-only">{t('standings.caption')}</caption>
        <thead>
          <tr>
            <th scope="col">{t('standings.rank')}</th>
            <th scope="col" className="table__start">
              {t('standings.team')}
            </th>
            <th scope="col" className="hide-below-md">
              <abbr title={t('standings.playedLong')}>{t('standings.played')}</abbr>
            </th>
            <th scope="col">
              <abbr title={t('standings.wonLong')}>{t('standings.won')}</abbr>
            </th>
            <th scope="col">
              <abbr title={t('standings.lostLong')}>{t('standings.lost')}</abbr>
            </th>
            <th scope="col">
              <abbr title={t('standings.gameDiffLong')}>{t('standings.gameDiff')}</abbr>
            </th>
            <th scope="col">
              <abbr title={t('standings.pointsLong')}>{t('standings.points')}</abbr>
            </th>
            <th scope="col">{t('standings.status')}</th>
          </tr>
        </thead>
        <tbody>
          {season.standings.map((s) => {
            const team = teams.get(s.teamId)
            if (!team) return null
            return (
              <tr key={s.teamId}>
                <td className="standings__rank">{s.rank}</td>
                <th scope="row" className="table__start">
                  <span className="standings__team-cell">
                    <TeamTag team={team} />
                    <span className="sr-only-below-md">{team.name}</span>
                  </span>
                </th>
                <td className="hide-below-md">{s.played}</td>
                <td>{s.won}</td>
                <td>{s.lost}</td>
                <td>{formatSigned(s.gameDiff, i18n.language)}</td>
                <td>{s.points}</td>
                <td>
                  {started && (
                    <span className={QUALIFICATION_CHIP[s.qualification]}>
                      <span className="hide-md-up">{t(`qualification.short.${s.qualification}`)}</span>
                      <span className="hide-below-md">{t(`qualification.${s.qualification}`)}</span>
                    </span>
                  )}
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
