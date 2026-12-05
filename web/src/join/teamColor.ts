import '../../../design-manual/team-color.js'
import type { CSSProperties } from 'react'
import { teamStyle } from '../season'

// The accounts API sends a team's color alone: the tag's text color comes
// from the team color rule (design-manual/team-color.js).
export const tagStyle = (color: string): CSSProperties => teamStyle({ color, textColor: teamColor.foreground(color) })
