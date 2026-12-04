import type { SyntheticEvent } from 'react'

// Self-hosted art in web/public/art/ — see design-manual/README.md, Imagery.
export const ART = {
  hero: '/art/rakuzan.webp',
  regularSeason: '/art/regular-season.webp',
  semifinal: '/art/semifinal.webp',
  final: '/art/final.webp',
} as const

// A missing image disappears and the design's gradient shows instead.
export function hideOnError(event: SyntheticEvent<HTMLImageElement>) {
  event.currentTarget.hidden = true
}
