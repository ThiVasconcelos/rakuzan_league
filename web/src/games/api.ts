import { apiClient } from '../api'
import type { Champion, Lane } from '../players/api'

// The championship game page's API (docs/players.md, Stats views;
// docs/league_rules.md, Championship games): a series' games as the admin
// typed or attached them. Shapes mirror the API; never duplicated.

export interface SeriesGame {
  number: number
  source: 'manual' | 'riot' // a typed scoreboard, or a Riot match
  matchId: string | null
  blueTeamId: number
  winnerTeamId: number
  duration: number // seconds
  playedAt: string
  players: GameLine[] // blue side first, by lane
  standouts: { win: Standout | null; loss: Standout | null } | null // null while withheld or without league means
}

// A side's standout: the line scored highest against the league's means at
// its position (1 = the mean).
export interface Standout {
  playerId: number
  score: number
}

export interface SeriesGames {
  games: SeriesGame[]
  standoutsHidden: 'poll_open' | null // why the standouts are withheld
}

export interface GameLine {
  playerId: number
  nickname: string
  teamId: number
  position: Lane
  champion: Champion
  kills: number
  deaths: number
  assists: number
  cs: number
  gold: number
  damage: number // to champions
  visionScore: number
  killParticipation: number | null // percent; null when the team's total is 0
  damageShare: number | null
  standIn: boolean // filled in for the team this game, off its roster (2026-12-13)
}

export const GAMES_CODES = ['invalid_series_id', 'series_not_found'] as const
export type GamesCode = (typeof GAMES_CODES)[number] | 'internal' | 'network'

const api = apiClient(GAMES_CODES)

export const fetchSeriesGames = (seriesId: number) => api.call<SeriesGames>('GET', `/api/series/${seriesId}/games`)

export const gamesErrorOf = api.errorOf
