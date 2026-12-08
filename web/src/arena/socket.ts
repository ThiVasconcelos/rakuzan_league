// Gnar Fu's socket (docs/arena.md, Architecture): one WebSocket to
// /api/arena/ws, JSON frames both ways, the messages typed here. The page
// owns the connection; this module only speaks the protocol.

export type Phase = 'play' | 'sudden' | 'over'

export interface Seat {
  id: number
  nickname: string
  champion: string
  klepto: boolean
  rengar: boolean // entered with Rengar's passive: a bounty per kill
}

export interface RoomInfo {
  id: number
  map: string // the map's name
  players: Seat[]
  left: number
  phase: Phase
  open?: boolean // the Wuju Temple: always there, anyone in and out
}

// Who sits in a room now (the temple's comings and goings).
// The training dummy's behaviour (docs/arena.md, Training).
export interface DummyOpts {
  throws: boolean
  special: boolean
  champion: string
  map?: string // the training ground's map by name
}

export interface SeatsMsg {
  type: 'seats'
  room: number
  players: Seat[]
}

export interface Money {
  prize: number
  kleptoStake: number
  kleptoPrize: number
  rengarStake: number
  rengarKill: number
}

// A player's line in the lobby's ranking (docs/arena.md, milestone 2).
export interface ArenaRank {
  playerId: number
  nickname: string
  matches: number
  wins: number
  losses: number
  kills: number
  won: number // Krakens the arena paid
  lost: number // Krakens staked at the door
}

export const ANY_QUEUE = -1 // "the first that fills"

export interface LobbyMsg {
  type: 'lobby'
  rooms: RoomInfo[]
  queues: { size: number; waiting: Seat[] }[] // 2, 3, 4 and ANY_QUEUE
  me?: Seat
  queued: number // the size waited in, ANY_QUEUE, or 0
  money: Money
  ranking: ArenaRank[]
  balance?: number // the viewer's Krakens
  found?: FoundMsg // the match waiting for this client's accept
  heroes?: Record<string, { speed: number; dash: number }> // each hero of the alley's walk (m/s) and dash (m)
}

// A match found: its players, how many accepted, the seconds left to answer.
export interface FoundMsg {
  type: 'found'
  size: number
  players: Seat[]
  accepted: number
  seconds: number
}

export interface Pillar {
  X: number
  Y: number
  W: number
  H: number
}

export interface StartMsg {
  type: 'start'
  room: number
  players: Seat[]
  watching: boolean
  training: boolean // one player and the dummy; no clock, no prize
  open?: boolean // the temple: no clock, no prize, the dead come back
  dummy?: DummyOpts // training: what the dummy does now
  maps?: string[] // training: the maps to pick from
  map: string // the map's name (docs/arena.md, The maps)
  width: number
  height: number
  pillars: Pillar[]
  holes: Pillar[] // no floor: a player's centre over one falls
  bridges?: Pillar[] // planks drawn over the river (the docks)
  cages?: [number, number][] // the crab's cages on the walls (the colosseum), in turn
}

export interface PlayerState {
  id: number
  x: number
  y: number
  dir: number
  alive: boolean
  holding: boolean
  dashing: boolean
  slash: boolean
  kills: number
  cooldown?: number // the dash's wait left, 0–1
  specials: number // uses of the special left
  specialCd?: number // the wait before the next, 0–1
  spin?: boolean // Garen spinning
  shield?: boolean // no damage lands (Sivir, Kai'Sa)
  stealth?: boolean // Kai'Sa: hidden from the others; the owner sees herself faded
  rush?: boolean // running faster than their speed: the wind at the feet
  windup?: boolean // Kai'Sa winding up a blow out of stealth: it lands in 0.7 s
  slipping?: boolean // on a banana peel
  slow?: boolean // the slowness after a slip
}

// What the specials leave behind (docs/arena.md, Specials).
export interface ShroomState {
  id: number
  owner: number
  x: number
  y: number
  fresh?: boolean // just planted: in everyone's sight for a second
}
// The colosseum's crab with its C4 (docs/arena.md, The maps).
export interface CrabState {
  id: number
  x: number
  y: number
  dir: number
  armed: boolean
  fuse?: number // seconds left once armed
}

export interface RocketState {
  id: number
  owner: number
  x: number
  y: number
}
export interface BlastState {
  id: number
  owner: number
  x: number
  y: number
  r: number
  burn: boolean // the flash is over: flames on the ground
  void?: boolean // a rift's burst: purple, no fire
}
export interface BoltState {
  id: number
  owner: number
  x: number
  y: number
}

export interface BoomState {
  owner: number
  x: number
  y: number
  returning: boolean
  stopped: boolean // on the floor after a clash
  big?: boolean // Sivir's shielded throw: bigger
}

export interface ArenaEvent {
  kind:
    | 'kill'
    | 'fall'
    | 'special'
    | 'bolt'
    | 'shroom'
    | 'boom'
    | 'throw'
    | 'catch'
    | 'slash'
    | 'punch'
    | 'block'
    | 'bounce'
    | 'drop'
    | 'sudden'
    | 'end'
    | 'respawn'
    | 'clash'
    | 'crab'
    | 'crabhit'
    | 'crabboom'
    | 'can'
    | 'fling'
    | 'slip'
    | 'rift'
    | 'riftboom'
    | 'gate'
    | 'treasure'
    | 'ball'
    | 'ballhit'
  player?: number
  by?: number
  cause?: 'slash' | 'spin' | 'boomerang' | 'fire' | 'bolt' | 'zone' | 'void' | 'spikes' // of a kill: the death effect
}

export interface StateMsg {
  type: 'state'
  t: number
  left: number
  phase: Phase
  halfW: number
  halfH: number
  players: PlayerState[]
  boomerangs: BoomState[]
  shrooms?: ShroomState[] // shown to the owner and to watchers only
  rockets?: RocketState[]
  bolts?: BoltState[]
  blasts?: BlastState[] // explosions, drawn for a moment
  crab?: CrabState // the colosseum's crab, when out
  treasure?: { x: number; y: number; krakens: number } // Krakens waiting for the first to reach them
  ball?: { id: number; x: number; y: number; dir: number; phase: 'rise' | 'roll' | 'sink'; left: number } // Shurima's spiked ball
  cans?: { id: number; x: number; y: number }[] // the alley's trash cans
  boat?: { x: number; y: number; w: number; h: number } // the tide cave's boat: a deck to ride across the pool
  peels?: { id: number; x: number; y: number }[] // banana peels on the floor
  rifts?: { id: number; x: number; y: number; r: number; left: number }[] // void rifts about to burst
  gates?: { id: number; x: number; y: number; w: number; h: number; phase: 'open' | 'warn' | 'closed'; left?: number }[] // the forge's crossings
  events?: ArenaEvent[]
}

export interface EndMsg {
  type: 'end'
  room: number
  winner: number
  won: number
  draw: boolean
  training: boolean
}

export interface ErrorMsg {
  type: 'error'
  code: string
}

export interface RTCMsg {
  type: 'rtc'
  sdp: string // the server's offer; rtc.ts answers
}

export type ServerMsg = LobbyMsg | StartMsg | StateMsg | EndMsg | ErrorMsg | RTCMsg | FoundMsg | SeatsMsg

export interface InputMsg {
  type: 'input'
  seq: number
  move: [number, number]
  aim: [number, number]
  throw?: boolean
  recall?: boolean // held: the boomerang comes home
  dash?: boolean
  slash?: boolean
  special?: boolean // Q
}

export type ClientMsg =
  | { type: 'hello'; champion: string }
  | { type: 'queue'; size: number; klepto: boolean; rengar: boolean }
  | { type: 'leave' } // also the no to a match found
  | { type: 'accept' }
  | { type: 'train' }
  | { type: 'dummy'; dummy: DummyOpts } // training: the dummy's behaviour and champion
  | { type: 'open' } // into the Wuju Temple
  | { type: 'watch'; room: number }
  | { type: 'rtc'; sdp?: string } // the fast lane: asked for, then the answer (rtc.ts)
  | InputMsg

export const ERROR_CODES = ['arena_full', 'broke', 'not_participant', 'in_match', 'invalid_queue', 'room_not_found', 'declined', 'elsewhere', 'replaced', 'internal'] as const
export type ErrorCode = (typeof ERROR_CODES)[number]

export const errorCode = (code: string): ErrorCode => ERROR_CODES.find((c) => c === code) ?? 'internal'

// Opens the socket; the handlers run on the page. The caller closes it.
export function connect(handlers: { onMessage: (m: ServerMsg) => void; onClose: (clean: boolean) => void }): WebSocket {
  const url = new URL('/api/arena/ws', location.href)
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
  const ws = new WebSocket(url)
  ws.onmessage = (event) => {
    try {
      handlers.onMessage(JSON.parse(String(event.data)) as ServerMsg)
    } catch {
      // A frame that is not JSON is dropped.
    }
  }
  ws.onclose = (event) => handlers.onClose(event.code === 1000)
  ws.onerror = () => {}
  return ws
}

export function send(ws: WebSocket | null, m: ClientMsg) {
  if (ws && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify(m))
}
