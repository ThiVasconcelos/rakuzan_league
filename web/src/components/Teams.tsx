import { useTranslation } from 'react-i18next'
import type { Team } from '../api'
import { teamStyle } from '../season'
import { TeamTag } from './TeamTag'

export function Teams({ teams }: { teams: Team[] }) {
  const { t } = useTranslation()

  return (
    <div className="grid-cards">
      {teams.map((team) => (
        <article key={team.id} className="card card--team" style={teamStyle(team)}>
          <div className="card__header">
            <TeamTag team={team} />
            <h3 className="card__title">{team.name}</h3>
          </div>
          <ul className="card__list">
            {team.roster.map((p) => (
              <li key={p.playerId}>
                {p.nickname}
                {p.position && <span className="text-muted"> · {t(`position.${p.position}`)}</span>}
                {p.president && <span className="text-muted"> · {t('teams.president')}</span>}
              </li>
            ))}
          </ul>
        </article>
      ))}
    </div>
  )
}
