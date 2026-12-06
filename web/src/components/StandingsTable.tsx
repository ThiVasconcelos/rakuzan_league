import { useTranslation } from 'react-i18next'
import type { Qualification, Season, Team } from '../api'
import { formatNumber } from '../format'
import { Icon, type IconName } from './Icon'
import { TeamLink } from './TeamTag'

// Chip and icon by qualification: design-manual/README.md → Chip.
const QUALIFICATION_CHIP: Record<Qualification, [string, IconName]> = {
  final: ['chip chip--gold', 'flag'],
  semifinal: ['chip chip--accent', 'check'],
  eliminated: ['chip', 'cross'],
  withdrawn: ['chip chip--warning', 'alert'],
}

export function StandingsTable({ season, teams }: { season: Season; teams: Map<number, Team> }) {
  const { t, i18n } = useTranslation()
  const n = (value: number) => formatNumber(value, i18n.language)
  // Before any result every team is level; a qualification would be noise.
  const started = season.progress.closed > 0

  return (
    <div className="card">
      <table className="table">
        <caption className="sr-only">{t('standings.caption')}</caption>
        <StandingsHead />
        <tbody>
          {season.standings.map((s) => {
            const team = teams.get(s.teamId)
            if (!team) return null
            const [chip, icon] = QUALIFICATION_CHIP[s.qualification]
            return (
              <tr key={s.teamId}>
                <td className="standings__rank">{n(s.rank)}</td>
                <th scope="row" className="table__start">
                  <TeamLink team={team} className="standings__team-cell" nameClassName="sr-only-below-md" />
                </th>
                <td className="hide-below-md">{n(s.played)}</td>
                <td>{n(s.won)}</td>
                <td>{n(s.lost)}</td>
                <td>{formatNumber(s.gameDiff, i18n.language, { signDisplay: 'exceptZero' })}</td>
                <td>{n(s.points)}</td>
                <td>
                  {/* A withdrawal shows whatever the progress: the team left. */}
                  {(started || s.qualification === 'withdrawn') && (
                    <span className={chip}>
                      <Icon name={icon} />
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

// Column names never depend on data: the loading skeleton shows them too.
export function StandingsHead() {
  const { t } = useTranslation()
  return (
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
  )
}
