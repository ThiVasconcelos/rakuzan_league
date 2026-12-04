import type { Team } from '../api'
import { teamStyle } from '../season'

// Decorative: every tag sits next to the team name (visible or sr-only).
export function TeamTag({ team }: { team: Team }) {
  return (
    <span className="tag" style={teamStyle(team)} aria-hidden="true">
      {team.tag}
    </span>
  )
}
