import type { TFunction } from 'i18next'
import type { CSSProperties } from 'react'
import type { Stage, Team } from './api'

// Team color comes from data; the API derives the readable text color.
export function teamStyle(team: Pick<Team, 'color' | 'textColor'>): CSSProperties {
  return { '--team': team.color, '--team-fg': team.textColor } as CSSProperties
}

export function stageTitle(t: TFunction, stage: Stage): string {
  return stage.kind === 'round' ? t('stage.round', { number: stage.number }) : t(`stage.${stage.kind}`)
}
