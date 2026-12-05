import type { TFunction } from 'i18next'
import type { CSSProperties } from 'react'
import type { Series, Stage, Team } from './api'

// Team color comes from data; the API derives the readable text color.
export function teamStyle(team: Pick<Team, 'color' | 'textColor'>): CSSProperties {
  return { '--team': team.color, '--team-fg': team.textColor } as CSSProperties
}

export function stageTitle(t: TFunction, stage: Stage): string {
  return stage.kind === 'round' ? t('stage.round', { number: stage.number }) : t(`stage.${stage.kind}`)
}

// Neither team showed up and both lost: a walkover stored 0–0
// (docs/league_rules.md, Weekly cycle).
export const isDoubleWalkover = (s: Pick<Series, 'status' | 'scoreA' | 'scoreB'>) =>
  s.status === 'walkover' && s.scoreA === s.scoreB
