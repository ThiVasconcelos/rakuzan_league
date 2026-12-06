import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { formatNumber } from '../format'
import { PLAYERS_PATH } from '../routes'
import {
  type CardFront,
  type Lane,
  LANES,
  type Overall,
  type PlayerSummary,
  type Profile,
  type Rank,
  type RoleSort,
  type TeamRef,
  type Unit,
  type View,
} from './api'

// Data Dragon, pinned to the version internal/cards/champions.json comes
// from (design-manual/README.md → Imagery).
const DDRAGON = 'https://ddragon.leagueoflegends.com/cdn'
const DDRAGON_VERSION = '16.23.1'

export const championIcon = (id: string) => `${DDRAGON}/${DDRAGON_VERSION}/img/champion/${id}.png`
export const championArt = (id: string) => `${DDRAGON}/img/champion/loading/${id}_0.jpg`
// A profile icon, as the claim's icon check asks the player to set it.
export const profileIcon = (id: number) => `${DDRAGON}/${DDRAGON_VERSION}/img/profileicon/${id}.png`
// Summoner's Rift, the minimap the kill and death map draws on.
export const riftMap = () => `${DDRAGON}/${DDRAGON_VERSION}/img/map/map11.png`

// A real value as the API sends it (docs/players.md → API): percentages
// 0–100, seconds (shown in minutes from one up), counts and rates. Big
// numbers lose their decimals; options add, e.g., a sign.
export function formatValue(value: number, unit: Unit, lng: string, options?: Intl.NumberFormatOptions): string {
  if (unit === 'percent') return formatNumber(value / 100, lng, { style: 'percent', maximumFractionDigits: 1, ...options })
  if (unit === 'seconds') {
    const minutes = Math.abs(value) >= 60
    return formatNumber(minutes ? value / 60 : value, lng, {
      style: 'unit',
      unit: minutes ? 'minute' : 'second',
      unitDisplay: 'short',
      maximumFractionDigits: minutes ? 1 : 0,
      ...options,
    })
  }
  const size = Math.abs(value)
  // A rare event's rate (0,002 per game) keeps its first digits.
  if (size > 0 && size < 0.1) return formatNumber(value, lng, { maximumSignificantDigits: 2, ...options })
  const digits = unit === 'ratio' || size < 10 ? 2 : size < 100 ? 1 : 0
  return formatNumber(value, lng, { maximumFractionDigits: digits, ...options })
}

// Every detail stat the site has words for (docs/riot_data.md → Details):
// each has its locale label and tip under stat.detail, which "Mais
// detalhes", the headline tiles and recent form all read; a key a newer
// API adds stays hidden until it gets words.
const STAT_KEYS = [
  'kills', 'deaths', 'assists', 'kda', 'killParticipation', 'takedownsPerMin', 'doubleKills', 'tripleKills',
  'quadraKills', 'pentaKills', 'firstBlood', 'soloKills', 'outnumberedKills', 'pickKillsWithAlly', 'immobilizeAndKill',
  'killsNearEnemyTurret', 'killsUnderOwnTurret', 'aces', 'perfectGames', 'ccPerMin', 'immobilizationsPerMin',
  'skillshotsHitPerMin', 'earlySkillshotsHit', 'skillshotsDodgedPerMin', 'quickDodgesPerMin', 'castsQ', 'castsW',
  'castsE', 'castsR', 'summonerCasts',
  'damage', 'damagePerMin', 'damageShare', 'physicalShare', 'magicShare', 'trueShare', 'buildingDamagePerMin',
  'epicMonsterDamagePerMin',
  'deathsPerMin', 'deadShare', 'damageTakenPerMin', 'mitigatedPerMin', 'damageTakenShare', 'healPerMin', 'timeDead',
  'longestAlive', 'lowHpSurvivals', 'ccSurvivals', 'bigHitSurvivals',
  'allyHealPerMin', 'allyShieldPerMin', 'saves', 'supportQuest',
  'csPerMin', 'laneCsPerMin', 'jungleCsPerMin', 'gold', 'goldPerMin', 'bountyGold', 'enemyJungleCs', 'buffsStolen',
  'scuttles',
  'visionScore', 'visionPerMin', 'wardsPlacedPerMin', 'controlWardsPerMin', 'controlWardsBought', 'controlWardsPlaced',
  'wardsKilledPerMin', 'visionVsLaneOpponent',
  'turretTakedowns', 'plates', 'firstTower', 'inhibitorTakedowns', 'nexusTakedowns', 'dragonTakedowns', 'dragonSoul',
  'elders', 'baronTakedowns', 'heraldTakedowns', 'voidgrubs', 'turretShare', 'epicShare', 'steals',
  'csAt10', 'maxCsLead', 'aheadAfterLaning', 'maxLevelLead', 'aheadEarlyLaning', 'earlyTakedowns', 'levelOneTakedowns',
  'gankKills', 'roamKills',
] as const
export type StatKey = (typeof STAT_KEYS)[number]
export const statKey = (key: string): StatKey | undefined => STAT_KEYS.find((k) => k === key)

const TIERS = [
  'IRON',
  'BRONZE',
  'SILVER',
  'GOLD',
  'PLATINUM',
  'EMERALD',
  'DIAMOND',
  'MASTER',
  'GRANDMASTER',
  'CHALLENGER',
] as const
type Tier = (typeof TIERS)[number]

const isTier = (tier: string): tier is Tier => TIERS.some((t) => t === tier)
// Apex tiers have no division.
const APEX: Tier[] = ['MASTER', 'GRANDMASTER', 'CHALLENGER']

// The rank as the League client writes it: "Ouro II · 54 PDL", "Mestre · 46 PDL".
export function rankLabel(t: TFunction<'players'>, rank: Rank): string {
  const tier = isTier(rank.tier) ? t(`tier.${rank.tier}`) : rank.tier
  const division = isTier(rank.tier) && APEX.includes(rank.tier) ? '' : ` ${rank.division}`
  return t('rank.label', { tier: `${tier}${division}`, lp: rank.lp })
}

// The players page tab in the URL: ?aba=free-agents, ?aba=funcoes, or none
// for the teams; the Funções tab's order: ?ordem=nota, or none for names.
export const TAB_PARAM = 'aba'
export const ROLES_TAB = 'funcoes'
export const RECORDS_TAB = 'recordes'
export const LEAGUE_TAB = 'campeonato' // the championship stats: by role and the champion meta
export const SORT_PARAM = 'ordem'
export const SORT_OVERALL = 'nota'

// A player page's role (?funcao=mid; none for the main role) and view
// (?visao=campeonato; none for the default).
export const ROLE_PARAM = 'funcao'
export const PAGE_VIEW_PARAM = 'visao'

export const isLane = (value: string | null): value is Lane => LANES.some((l) => l === value)
// The page's role: a lane, or every lane together ("Geral", `?funcao=geral`,
// the API's position=all — the user, 2026-12-06).
export const ALL_ROLE = 'all'
export type Role = Lane | typeof ALL_ROLE
const ALL_ROLE_PARAM = 'geral'
export const roleOfParam = (value: string | null): Role | '' => (value === ALL_ROLE_PARAM ? ALL_ROLE : isLane(value) ? value : '')
export const roleParam = (role: Role) => (role === ALL_ROLE ? ALL_ROLE_PARAM : role)

// The players page anchor of a role group; "no role yet" has its own.
export const NO_ROLE = 'sem-funcao'
export const roleAnchor = (position: Lane | null) => position ?? NO_ROLE

// A role group as the list a visitor walks with previous / next, in the
// order the tab showed it: funcoes-mid by name, funcoes-mid-nota by the Nota.
const ROLE_LIST = 'funcoes-'
const BY_OVERALL = `-${SORT_OVERALL}`
export const roleList = (position: Lane | null, sort: RoleSort = 'name') =>
  `${ROLE_LIST}${roleAnchor(position)}${sort === 'overall' ? BY_OVERALL : ''}`
// A role list's role and order; undefined for any other list.
export function listRole(from: string): { position: Lane | null; sort: RoleSort } | undefined {
  if (!from.startsWith(ROLE_LIST)) return undefined
  const rest = from.slice(ROLE_LIST.length)
  const sort: RoleSort = rest.endsWith(BY_OVERALL) ? 'overall' : 'name'
  const anchor = sort === 'overall' ? rest.slice(0, -BY_OVERALL.length) : rest
  if (isLane(anchor)) return { position: anchor, sort }
  return anchor === NO_ROLE ? { position: null, sort } : undefined
}

// The view a player's role was measured in, as their Funções card opens
// it: the championship for a role from championship games, else none (the
// page's default).
export const roleView = (p: Pick<PlayerSummary, 'role'>): View | undefined => (p.role.source === 'league' ? 'league' : undefined)

// "Mais detalhes" open on a player's page, and its view:
// ?detalhes=ranqueadas, ?detalhes=campeonato.
export const DETAILS_PARAM = 'detalhes'
export const VIEW_PARAM: Record<View, string> = { ranked: 'ranqueadas', league: 'campeonato' }
// Its champion filter, by Data Dragon id: ?campeao=Ahri; none for every champion.
export const CHAMPION_PARAM = 'campeao'

// The list a visitor walks with previous / next: a team, by its lowercase
// tag (also its anchor on the players page), or the free agents.
export const FREE_AGENTS = 'free-agents'

export const teamKey = (team: Pick<TeamRef, 'tag'>) => team.tag.toLowerCase()

// A player's page; from names the list the visitor came from, role and
// view what the page opens on.
export function playerPath(player: { id: number; slug: string }, from?: string, role?: Role | null, view?: View): string {
  const query = new URLSearchParams()
  if (from) query.set('de', from)
  if (role) query.set(ROLE_PARAM, roleParam(role))
  if (view) query.set(PAGE_VIEW_PARAM, VIEW_PARAM[view])
  const path = `${PLAYERS_PATH}/${player.id}-${player.slug}`
  return query.size > 0 ? `${path}?${query}` : path
}

// What the front of a card shows: a list entry has it all, a profile too.
export interface FrontData extends CardFront {
  id: number
  nickname: string
  riotId: string | null
  team: TeamRef | null
  substitute: boolean
}

export const frontOf = (profile: Profile): FrontData => ({
  ...profile.card,
  ...profile.card.player,
  substitute: profile.substitute,
})

// The translation key (common namespace) of the position a card names: a
// substitute is "Reserva" whatever lane they play; else the lane, if known.
export function positionKey(
  front: Pick<FrontData, 'position' | 'substitute'>,
): `position.${Lane}` | 'position.substitute' | undefined {
  if (front.substitute) return 'position.substitute'
  return front.position ? `position.${front.position}` : undefined
}

// Where the Nota Rakuzan stands, in words: its tip and the player page say it.
export function useOverallText(overall: Overall): string {
  const { t } = useTranslation(['players', 'translation'])
  const position = overall.position ? t(`position.${overall.position}`, { ns: 'translation' }) : ''
  return t(`overall.status.${overall.status}`, { count: overall.games, peers: overall.peers, position })
}
