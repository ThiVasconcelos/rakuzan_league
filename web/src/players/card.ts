import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { formatNumber } from '../format'
import { PLAYERS_PATH } from '../routes'
import type { CardFront, Lane, Overall, Profile, Rank, TeamRef, Unit, View } from './api'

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

// The players page tab in the URL: ?aba=free-agents, or none for the teams.
export const TAB_PARAM = 'aba'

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

// A player's page; from names the list the visitor came from.
export function playerPath(player: { id: number; slug: string }, from?: string): string {
  const path = `${PLAYERS_PATH}/${player.id}-${player.slug}`
  return from ? `${path}?de=${encodeURIComponent(from)}` : path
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
