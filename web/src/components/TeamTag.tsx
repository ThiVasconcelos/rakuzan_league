import { useState } from 'react'
import { Link } from 'react-router'
import type { Team } from '../api'
import { teamKey } from '../players/card'
import { PLAYERS_PATH } from '../routes'
import { teamStyle } from '../season'

// What a tag and a team link need: a season team or a player's team, with
// its image where the API tells it.
type TeamLike = Pick<Team, 'tag' | 'name' | 'color' | 'textColor'> & { logoUrl?: string | null }

interface TagProps {
  team: TeamLike
  size?: 'lg' // a group's head; the place it sits in sizes the others
  className?: string // the place's own layout, e.g. the card's corner
}

// Decorative: every tag sits next to the team name (visible or sr-only).
// With an image, the circle shows it from the default size up and the
// letters below that (design-manual → Team logo); an image that fails to
// load gives the letters back.
export function TeamTag({ team, size, className }: TagProps) {
  const [broken, setBroken] = useState<string | null>(null) // the image URL that failed
  const logo = team.logoUrl && team.logoUrl !== broken ? team.logoUrl : null
  const classes = ['tag', size && `tag--${size}`, logo && 'tag--logo', className].filter(Boolean).join(' ')
  return (
    <span className={classes} style={teamStyle(team)} aria-hidden="true">
      {logo ? (
        <>
          <img className="tag__logo" src={logo} alt={team.name} onError={() => setBroken(logo)} />
          <span className="tag__letters">{team.tag}</span>
        </>
      ) : (
        team.tag
      )}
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
