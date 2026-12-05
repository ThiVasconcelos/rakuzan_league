import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Team } from '../api'
import { PLAYERS_PATH } from '../routes'
import { teamStyle } from '../season'
import { TeamLink } from './TeamTag'

// The home teaser of the players page (design-manual → Team teaser): each
// team, in standings order as the API lists them, with its players as
// links, then the way into the full list. A player's link has no slug; the
// player page adds it.
export function Teams({ teams }: { teams: Team[] }) {
  const { t } = useTranslation()

  return (
    <>
      <div className="grid-cards">
        {teams.map((team) => (
          <article key={team.id} className="card card--team team-teaser" style={teamStyle(team)}>
            <h3 className="team-teaser__title">
              <TeamLink team={team} className="team-teaser__team" />
            </h3>
            <ul className="team-teaser__players">
              {team.roster.map((p) => (
                <li key={p.playerId}>
                  <Link to={`${PLAYERS_PATH}/${p.playerId}`}>{p.nickname}</Link>
                </li>
              ))}
            </ul>
          </article>
        ))}
      </div>
      <p className="team-teaser__more">
        <Link className="btn btn--primary" to={PLAYERS_PATH}>
          {t('teams.cta')}
        </Link>
      </p>
    </>
  )
}
