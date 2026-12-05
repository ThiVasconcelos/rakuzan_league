import { Link } from 'react-router'
import type { Team } from '../api'
import { teamKey } from '../players/card'
import { PLAYERS_PATH } from '../routes'
import { teamStyle } from '../season'

// What a tag and a team link need: a season team or a player's team.
type TeamLike = Pick<Team, 'tag' | 'name' | 'color' | 'textColor'>

// Decorative: every tag sits next to the team name (visible or sr-only).
export function TeamTag({ team }: { team: TeamLike }) {
  return (
    <span className="tag" style={teamStyle(team)} aria-hidden="true">
      {team.tag}
    </span>
  )
}

interface LinkProps {
  team: TeamLike
  className?: string // the layout of the place it sits in
  nameClassName?: string // e.g. sr-only-below-md where only the tag shows
}

// Tag and name as one link to the team's group on the players page
// (design-manual → Team link; its anchor is the group's id, teamKey).
export function TeamLink({ team, className, nameClassName }: LinkProps) {
  return (
    <Link className={className ? `team-link ${className}` : 'team-link'} to={`${PLAYERS_PATH}#${teamKey(team)}`}>
      <TeamTag team={team} />
      <span className={nameClassName ? `team-link__name ${nameClassName}` : 'team-link__name'}>{team.name}</span>
    </Link>
  )
}
