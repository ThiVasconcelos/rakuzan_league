import { JOIN_PATH } from '../routes'

// The join page's three ways in (docs/league_rules.md: Player registration,
// Linking a Discord account to a player), by their value in the URL:
// /participar?via=sou-eu. ?jogador={id} preselects the player a claim is
// about.
export const PATHS = { claim: 'sou-eu', freeAgent: 'free-agent', team: 'time' } as const
export type JoinPathKey = keyof typeof PATHS
export const PATH_KEYS = Object.keys(PATHS) as JoinPathKey[]
export const VIA_PARAM = 'via'
export const PLAYER_PARAM = 'jogador'

// The chosen flow's region: links to a flow scroll it into view.
export const FLOW_ID = 'pedido'

// A link to a flow on the join page, from any page; a claim's can name its
// player, so it opens on "É você?".
export function flowLink(key: JoinPathKey, playerId?: number) {
  const params = new URLSearchParams({ [VIA_PARAM]: PATHS[key] })
  if (playerId !== undefined) params.set(PLAYER_PARAM, String(playerId))
  return { pathname: JOIN_PATH, search: `?${params}`, hash: FLOW_ID }
}
