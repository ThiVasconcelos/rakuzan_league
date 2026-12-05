import { useTranslation } from 'react-i18next'
import type { Season, Series, Stage, Team } from '../../api'
import { stageTitle } from '../../season'

// What the bet screen needs to name the ids the tavern API returns: the
// season's teams, and each series with its stage.
export interface Fixtures {
  teams: Map<number, Team>
  series: Map<number, { stage: Stage; series: Series }>
  timezone: string
}

export function fixturesOf(season: Season): Fixtures {
  const series = new Map<number, { stage: Stage; series: Series }>()
  for (const stage of season.stages) for (const s of stage.series) series.set(s.id, { stage, series: s })
  return { teams: new Map(season.teams.map((team) => [team.id, team])), series, timezone: season.timezone }
}

// Names a series by its teams' tags ("JDG × MDP"), or by its stage while a
// side is unknown.
export function useFixtureName(fixtures: Fixtures): (seriesId: number) => string {
  const { t } = useTranslation('tavern')
  const { t: tl } = useTranslation()
  return (seriesId) => {
    const fixture = fixtures.series.get(seriesId)
    if (!fixture) return ''
    const { teamA, teamB } = fixture.series
    const a = teamA === null ? undefined : fixtures.teams.get(teamA)
    const b = teamB === null ? undefined : fixtures.teams.get(teamB)
    return a && b ? t('fixture', { a: a.tag, b: b.tag }) : stageTitle(tl, fixture.stage)
  }
}
