import type { Page, Route } from '@playwright/test'

// Faked player card v2 data for the players specs (docs/players.md → API):
// the e2e server collects no Riot data and has no championship game, so
// every real card is empty. Pitbull gets a full card with both series and
// a provisional Nota Rakuzan, Bigode a ranked-only card, Jovi a support's
// ranked card, Koba (no Riot account) a championship series; one free
// agent joins the board. Data Dragon art is blocked; the cards fall back
// to their placeholders.

export const RANK = { tier: 'MASTER', division: 'I', lp: 46, wins: 433, losses: 440 }
export const STATS = { kda: 2.08, csPerMin: 6.3, winRate: 49.6 }
const VELKOZ = { id: 'Velkoz', name: "Vel'Koz" }
const NO_STATS = { kda: null, csPerMin: null, winRate: null }
export const CHAMPIONS = [
  { ...VELKOZ, games: 44, winRate: 45.5, kda: 2.22 },
  { id: 'Shyvana', name: 'Shyvana', games: 35, winRate: 57.1, kda: 2.51 },
  { id: 'Vayne', name: 'Vayne', games: 22, winRate: 45.5, kda: 1.66 },
]

export const NO_OVERALL = { value: null, status: 'no_games', position: null, games: 0, peers: 0 }
export const OVERALL = { value: 68, status: 'provisional', position: 'jungle', games: 4, peers: 5 }
const KOBA_OVERALL = { value: 61, status: 'ok', position: 'mid', games: 7, peers: 4 }

type Metric = [key: string, value: number, unit: string, agg: string, score: number, anchors?: [number, number, number]]
const axis = (score: number, kind: string, games: number, small: boolean, metrics: Metric[]) => ({
  score,
  kind,
  games,
  small,
  metrics: metrics.map(([key, value, unit, agg, s, knots]) => ({
    key,
    value,
    unit,
    agg,
    score: s,
    anchors: knots ? { floor: knots[0], typical: knots[1], excellence: knots[2] } : null,
  })),
})

export const RANKED = {
  games: 200,
  position: 'jungle',
  values: {
    fighting: axis(66, 'league', 200, false, [
      ['killParticipation', 58.2, 'percent', 'median', 64],
      ['takedownsPerMin', 0.61, 'perMin', 'median', 70],
    ]),
    damage: axis(52, 'standard', 200, false, [
      ['damagePerMin', 612.4, 'perMin', 'median', 55],
      ['damageShare', 17.9, 'percent', 'median', 50],
    ]),
    survival: axis(61, 'standard', 200, false, [
      ['deathsPerMin', 0.2, 'perMin', 'median', 62],
      ['deadShare', 10.1, 'percent', 'median', 60],
    ]),
    farming: axis(74, 'standard', 200, false, [['csPerMin', 8.3, 'perMin', 'median', 74, [5.1, 6.1, 8.2]]]),
    gold: axis(71, 'standard', 200, false, [['goldPerMin', 452.1, 'perMin', 'median', 71]]),
    vision: axis(57, 'standard', 200, false, [
      ['visionPerMin', 0.95, 'perMin', 'median', 58],
      ['controlWardsPerMin', 0.06, 'perMin', 'mean', 55],
      ['wardsKilledPerMin', 0.12, 'perMin', 'median', 57],
    ]),
    earlyGame: axis(58, 'league', 200, false, [
      ['csAt10', 60.5, 'count', 'median', 55],
      ['maxCsLead', 16, 'count', 'median', 57],
      ['laningLead', 22.5, 'percent', 'mean', 62],
    ]),
    precision: axis(81, 'league', 200, false, [['skillshotsHitPerMin', 1.62, 'perMin', 'median', 81]]),
    evasion: axis(60, 'league', 200, false, [
      ['skillshotsDodgedPerMin', 0.76, 'perMin', 'median', 61],
      ['quickDodgesPerMin', 0.08, 'perMin', 'mean', 59],
    ]),
  },
  missing: {},
}

// A support: farming does not apply there; gold is its economy.
export const SUPPORT = {
  ...RANKED,
  games: 80,
  position: 'support',
  values: {
    ...RANKED.values,
    // Scored on the mid/top knots: low by nature, shown all the same.
    farming: axis(21, 'standard', 80, false, [['csPerMin', 4.8, 'perMin', 'median', 21]]),
    gold: axis(64, 'standard', 80, false, [['goldPerMin', 318.4, 'perMin', 'median', 64]]),
    vision: axis(82, 'standard', 80, false, [['visionPerMin', 3.1, 'perMin', 'median', 82]]),
  },
}

export const LEAGUE = {
  games: 4,
  position: 'jungle',
  values: {
    fighting: axis(70, 'league', 4, true, [
      ['killParticipation', 64.1, 'percent', 'mean', 69],
      ['takedownsPerMin', 0.68, 'perMin', 'mean', 72],
    ]),
    damage: axis(55, 'standard', 4, true, [
      ['damagePerMin', 640.2, 'perMin', 'mean', 58],
      ['damageShare', 18.4, 'percent', 'mean', 52],
    ]),
    survival: axis(66, 'standard', 4, true, [['deathsPerMin', 0.17, 'perMin', 'mean', 66]]),
    farming: axis(69, 'standard', 4, true, [['csPerMin', 7.9, 'perMin', 'mean', 69]]),
    gold: axis(69, 'standard', 4, true, [['goldPerMin', 448, 'perMin', 'mean', 69]]),
    vision: axis(62, 'standard', 4, true, [['visionPerMin', 1.08, 'perMin', 'mean', 62]]),
    earlyGame: null,
    precision: null,
    evasion: null,
  },
  missing: { earlyGame: 'no_data', precision: 'no_data', evasion: 'no_data' },
}

// Per-role views (docs/players.md): each view's games per role, the role's
// headline tiles and recent form. Pitbull plays jungle (ranked and
// championship) and some mid; a role he has no ranked games at is dimmed.
const LANES = ['top', 'jungle', 'mid', 'bot', 'support'] as const
type Lane = (typeof LANES)[number]
const roleGames = (games: Partial<Record<Lane, [number, number]>>) =>
  LANES.map((position) => ({ position, games: games[position]?.[0] ?? 0, wins: games[position]?.[1] ?? 0 }))
const NO_ROLES = { ranked: roleGames({}), league: roleGames({}) }
export const PITBULL_ROLES = {
  ranked: roleGames({ top: [9, 4], jungle: [200, 110], mid: [60, 33], bot: [10, 4] }),
  league: roleGames({ jungle: [4, 3], mid: [1, 0] }),
}

type Tile = [key: string, value: number | null, unit: string, agg: string, games: number, reference: number | null, small?: boolean]
const tiles = (list: Tile[]) =>
  list.map(([key, value, unit, agg, games, reference, small = false]) => ({ key, value, unit, agg, games, reference, small }))
const form = (games: number, blocks: [key: string, unit: string, recent: number, season: number][]) => ({
  recent: 20,
  games,
  blocks: blocks.map(([key, unit, recent, season]) => ({ key, unit, agg: key === 'kda' ? 'ratio' : key === 'winRate' ? 'rate' : 'median', recent, season })),
})

// Pitbull at his main role (jungle), and at mid.
export const JUNGLE = {
  headlines: {
    ranked: tiles([
      ['killParticipation', 58.2, 'percent', 'median', 200, 51],
      ['epicShare', 41.3, 'percent', 'median', 200, 38],
      ['gankKills', 2.1, 'count', 'median', 200, 1.8],
      ['csPerMin', 6.4, 'perMin', 'median', 200, 5.8],
    ]),
    league: tiles([
      ['killParticipation', 64.1, 'percent', 'mean', 4, 60.2, true],
      ['damageShare', 18.4, 'percent', 'mean', 4, 17.1, true],
      ['csPerMin', 6.9, 'perMin', 'mean', 4, 6.1, true],
      ['goldPerMin', 448, 'perMin', 'mean', 4, 431, true],
    ]),
  },
  form: form(200, [
    ['winRate', 'percent', 55, 50.2],
    ['kda', 'ratio', 2.31, 2.31],
    ['killParticipation', 'percent', 61.5, 58.2],
    ['epicShare', 'percent', 38.4, 41.3],
  ]),
  byLength: {
    tile: { key: 'killParticipation', unit: 'percent', agg: 'median' },
    buckets: [
      { from: 0, to: 25, games: 38, winRate: 63.2, value: 61 },
      { from: 25, to: 30, games: 71, winRate: 54.9, value: 58.4 },
      { from: 30, to: 35, games: 62, winRate: 51.6, value: 57 },
      { from: 35, to: null, games: 29, winRate: 48.3, value: 55.1 },
    ],
  },
}
export const MID = {
  headlines: {
    ranked: tiles([
      ['damagePerMin', 702.5, 'perMin', 'median', 60, 685],
      ['laningLead', 46.7, 'percent', 'rate', 60, 50],
      ['csPerMin', 8.9, 'perMin', 'median', 60, 7.2],
      ['killParticipation', 54.3, 'percent', 'median', 60, 52],
    ]),
    league: tiles([['killParticipation', 50, 'percent', 'mean', 1, null, true]]),
  },
  form: form(60, [
    ['winRate', 'percent', 60, 55],
    ['kda', 'ratio', 2.8, 2.5],
    ['killParticipation', 'percent', 52, 54.3],
    ['damagePerMin', 'perMin', 720, 702.5],
  ]),
}
const MID_RANKED = {
  ...RANKED,
  games: 60,
  position: 'mid',
  values: {
    ...RANKED.values,
    farming: axis(88, 'standard', 60, false, [['csPerMin', 8.9, 'perMin', 'median', 88, [5.5, 6.9, 9.2]]]),
    damage: axis(63, 'standard', 60, false, [['damagePerMin', 702.5, 'perMin', 'median', 63]]),
  },
}

// Champion tables per view and role ("" is the main role).
type Row = [id: string, name: string, games: number, wins: number, kda: number, cs: number, dmg: number, kp: number | null, ahead: number | null]
const rows = (list: Row[]) =>
  list.map(([id, name, games, wins, kda, csPerMin, damagePerMin, killParticipation, laningLead]) => ({
    id,
    name,
    games,
    wins,
    kda,
    csPerMin,
    damagePerMin,
    killParticipation,
    laningLead,
  }))
export const CHAMPION_TABLES = {
  ranked: {
    jungle: rows([
      ['Shyvana', 'Shyvana', 35, 20, 2.51, 6.6, 590, 57.1, 40],
      ['Nunu', 'Nunu e Willump', 20, 13, 3.02, 5.9, 410, 63.4, 35],
      ['Heimerdinger', 'Heimerdinger', 12, 5, 1.9, 6.1, 655, 52.2, 25],
      ['Kindred', 'Kindred', 4, 3, 4.1, 6.8, 720, 60, 50],
    ]),
    mid: rows([
      ['Velkoz', "Vel'Koz", 44, 20, 2.22, 7.9, 760, 55, 48],
      ['Ahri', 'Ahri', 9, 6, 3.3, 8.2, 690, 58, 55],
    ]),
  },
  league: {
    jungle: rows([
      ['Shyvana', 'Shyvana', 2, 2, 4.5, 7.1, 610, null, null],
      ['Velkoz', "Vel'Koz", 2, 1, 2.5, 6.6, 590, null, null],
    ]),
    mid: rows([['Velkoz', "Vel'Koz", 1, 0, 1.5, 7, 640, null, null]]),
  },
} as const

const stat = (key: string, agg: string, unit: string, value: number, reference: number | null, axisKey: string | null = null, perGame: number | null = null) => ({
  key,
  agg,
  unit,
  value,
  perGame,
  games: 200, // the view's own; details() sets it per view
  reference,
  axis: axisKey,
})

export const TIMELINE = {
  games: 10,
  goldAt: [5, 10, 15, 20, 25, 30].map((minute, i) => ({ minute, value: [1586, 3420, 5610, 7905, 10120, 12480][i], games: i < 5 ? 10 : 7 })),
  laneDiff: [
    { minute: 10, gold: -120, cs: 3.1, xp: -40, level: 0.2, games: 9 },
    { minute: 15, gold: 310, cs: 5, xp: 120, level: 0.3, games: 8 },
  ],
  earlyTakedowns: 1.4,
  points: {
    kills: [[0.08, 0.3, 7], [0.5, 0.5, 12], [0.3, 0.62, 9]],
    deaths: [[0.55, 0.38, 12], [0.92, 0.85, 25]],
    assists: [[0.45, 0.45, 14]],
  },
}

export function details(view: 'ranked' | 'league') {
  const league = view === 'league'
  const typ = league ? 'mean' : 'median'
  return {
    view,
    status: 'ok',
    queue: league ? null : 'solo',
    position: 'jungle',
    games: league ? 4 : 200,
    benchmark: '2026.1',
    // Each stat over the view's games; CS at 10 only where a timeline is.
    groups: [
      {
        key: 'combat',
        stats: [
          stat('kills', typ, 'count', 5, 4),
          stat('killParticipation', typ, 'percent', league ? 64.1 : 58.2, 51, 'fighting'),
          stat('pentaKills', 'total', 'count', 3, 0.002, null, 0.02),
          stat('firstBlood', 'rate', 'percent', 31.5, 24.1),
          stat('castsQ', typ, 'perMin', 4.12, null),
        ],
      },
      { key: 'damage', stats: [stat('damagePerMin', typ, 'perMin', 612.4, 685, 'damage'), stat('physicalShare', 'ratio', 'percent', 31.2, 44)] },
      { key: 'survival', stats: [stat('timeDead', typ, 'seconds', 142, 118), stat('deadShare', typ, 'percent', 10.1, 10.4, 'survival')] },
      { key: 'farm', stats: [stat('csPerMin', typ, 'perMin', 8.3, 6.7, 'farming'), stat('goldPerMin', typ, 'perMin', 452.1, 450, 'gold')] },
      { key: 'vision', stats: [stat('visionPerMin', typ, 'perMin', 0.95, 0.87, 'vision'), stat('controlWardsPerMin', 'mean', 'perMin', 0.06, 0.05, 'vision')] },
      { key: 'objectives', stats: [stat('dragonTakedowns', typ, 'count', 1.5, 1.2)] },
      { key: 'early', stats: [stat('csAt10', typ, 'count', 60.5, 67.5, 'earlyGame')] },
    ].map((g) => ({ ...g, stats: g.stats.map((s) => ({ ...s, games: league ? 4 : s.key === 'csAt10' ? 10 : 200 })) })),
    timeline: league ? null : TIMELINE,
    champion: null,
    champions: [],
    minChampionGames: league ? 1 : 10,
  }
}

const OPPONENT = { id: 4, tag: 'JDG', name: 'Já Deu Gala', color: '#7b3fe4', textColor: '#ffffff' }
const game = (i: number, league: boolean) => ({
  matchId: league ? null : `BR1_33101925${90 + i}`,
  source: league ? 'manual' : 'riot',
  queue: league ? 'league' : 'solo',
  series: league ? { id: 12, game: i + 1, opponent: OPPONENT } : null,
  playedAt: `2026-12-0${4 - (i % 3)}T21:${10 + i}:00Z`,
  duration: 1964 - i * 60,
  position: 'jungle',
  champion: i === 2 ? { id: 'Heimerdinger', name: 'Heimerdinger' } : i % 2 ? { id: 'Shyvana', name: 'Shyvana' } : VELKOZ,
  win: i % 2 === 0,
  kills: 5 + i,
  deaths: 2,
  assists: 9,
  cs: 245,
  gold: 13002,
  damage: 24311,
  visionScore: 31,
  killParticipation: 52,
  damageShare: 24.1,
  csAt10: league ? null : 78,
  badges: i === 0 ? [{ key: 'pentakill', value: 2 }, { key: 'firstBlood', value: 1 }] : [],
  endGold: i === 2 ? null : { lane: i === 1 ? null : -1200 + 2600 * i, team: 4000 },
  timeline: league ? null : { goldDiff10: -534, csDiff10: 2, xpDiff10: -86, goldDiff15: null, csDiff15: null, xpDiff15: null },
})
export const GAMES = { ranked: [0, 1, 2].map((i) => game(i, false)), league: [0, 1].map((i) => game(i, true)) }

// No role yet: every field null (docs/players.md → API).
const NO_ROLE = { position: null, source: null, games: 0, wins: 0, share: null, champion: null, also: null }

// A free agent with no Riot account, only on the faked list.
export const FREE_AGENT = {
  id: 9001,
  slug: 'free-kick',
  nickname: 'Free Kick',
  riotId: 'free#kick',
  team: null,
  president: false,
  freeAgent: true,
  substitute: false,
  linked: true,
  status: 'no_riot_account',
  position: null,
  queue: null,
  rank: null,
  stats: NO_STATS,
  mainChampion: null,
  overall: NO_OVERALL,
  role: NO_ROLE,
}

// A page that moves on while its request is patched disposes the response:
// nothing is left to answer then.
export const patch = (handler: (route: Route) => Promise<void>) => async (route: Route) => {
  try {
    await handler(route)
  } catch (err) {
    if (!String(err).includes('disposed')) throw err
  }
}

// The server's own shapes until it carries v2 and the role views (no Nota,
// no series, no roles): a no-op once it does.
// The list's radar: a series' scores in axis order (web/src/players/api.ts AXES).
const AXES = ['fighting', 'damage', 'survival', 'farming', 'gold', 'vision', 'earlyGame', 'precision', 'evasion']
const radar = (view: 'ranked' | 'league', series: { values: Record<string, { score: number } | null> }) => ({
  view,
  scores: AXES.map((a) => series.values[a]?.score ?? null),
})

export function v2List(body: { players: { overall?: unknown; role?: unknown; radar?: unknown }[] }) {
  for (const p of body.players) {
    p.overall ??= NO_OVERALL
    p.role ??= NO_ROLE
    p.radar ??= null
  }
}
export function v2Profile(body: { card?: { overall?: unknown; axes?: object; roles?: unknown; headlines?: unknown; form?: unknown } }) {
  const card = body.card
  if (!card) return
  card.overall ??= NO_OVERALL
  if (!card.axes || !('benchmark' in card.axes)) card.axes = { benchmark: '2026.1', ranked: null, league: null }
  card.roles ??= NO_ROLES
  card.headlines ??= { ranked: [], league: [] }
  card.form ??= null
}

// The role a request asks for (?position=), or "" for the main one.
const roleOf = (url: string) => new URL(url).searchParams.get('position') ?? ''

interface Fakes {
  overall?: typeof OVERALL // Pitbull's Nota Rakuzan
  league?: boolean // whether Pitbull has championship games
  kobaLeague?: boolean // whether Koba (no Riot account) has championship games
}

// Routes the players API through the fakes above.
export async function fakeCards(page: Page, { overall = OVERALL, league = true, kobaLeague = false }: Fakes = {}) {
  await page.route('https://ddragon.leagueoflegends.com/**', (route) => route.abort())
  await page.route('**/api/players', patch(async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    v2List(body)
    for (const p of body.players) {
      // Only the faked players have a role: the seed gives some a roster
      // position (a role "by the roster"), which would move them between groups.
      p.role = NO_ROLE
      if (p.nickname === 'Pitbull')
        Object.assign(p, {
          status: 'ok',
          position: 'jungle',
          queue: 'solo',
          rank: RANK,
          stats: STATS,
          mainChampion: VELKOZ,
          overall: league ? overall : NO_OVERALL,
          radar: radar('ranked', RANKED),
          role: league
            ? { position: 'jungle', source: 'league', games: 4, wins: 3, share: 80, champion: { id: 'Shyvana', name: 'Shyvana' }, also: { position: 'mid', share: 20 } }
            : { position: 'jungle', source: 'roster', games: 480, wins: 241, share: 86, champion: { id: 'Shyvana', name: 'Shyvana' }, also: null },
        })
      if (p.nickname === 'Bigode')
        Object.assign(p, {
          status: 'ok',
          position: 'mid',
          queue: 'solo',
          rank: RANK,
          stats: STATS,
          radar: radar('ranked', RANKED),
          role: { position: 'mid', source: 'roster', games: 120, wins: 66, share: 100, champion: VELKOZ, also: null },
        })
      if (p.nickname === 'Jovi')
        Object.assign(p, {
          status: 'ok',
          position: 'support',
          queue: 'solo',
          rank: RANK,
          stats: STATS,
          overall: { value: 74, status: 'ok', position: 'support', games: 6, peers: 4 },
          radar: radar('ranked', SUPPORT),
          role: { position: 'support', source: 'roster', games: 80, wins: 44, share: 100, champion: null, also: null },
        })
      if (p.nickname === 'Koba') {
        p.role = { position: 'mid', source: kobaLeague ? 'league' : 'roster', games: kobaLeague ? 7 : 0, wins: kobaLeague ? 4 : 0, share: kobaLeague ? 100 : null, champion: null, also: null }
        if (kobaLeague) Object.assign(p, { overall: KOBA_OVERALL, radar: radar('league', LEAGUE) })
      }
    }
    body.players.push(FREE_AGENT)
    await route.fulfill({ response, json: body })
  }))
  await page.route('**/api/players/*', patch(async (route) => {
    if (route.request().url().endsWith(`/${FREE_AGENT.id}`)) {
      const { id, nickname, riotId, team, position } = FREE_AGENT
      await route.fulfill({
        json: {
          slug: FREE_AGENT.slug,
          president: false,
          freeAgent: true,
          substitute: false,
          card: {
            status: 'no_riot_account',
            player: { id, nickname, riotId, position, team },
            queue: null,
            games: 0,
            rank: null,
            stats: NO_STATS,
            mainChampion: null,
            overall: NO_OVERALL,
            axes: { benchmark: '2026.1', ranked: null, league: null },
            topChampions: [],
            highlights: [],
          },
          ranks: { solo: null, flex: null },
          champions: [],
          firstGame: null,
          minGames: 15,
        },
      })
      return
    }
    const url = new URL(route.request().url())
    const role = roleOf(url.href)
    url.search = ''
    const response = await route.fetch({ url: url.href })
    const body = await response.json()
    v2Profile(body)
    const card = body.card
    if (card) {
      const nickname = card.player.nickname
      if (nickname === 'Pitbull') {
        Object.assign(card, {
          status: 'ok',
          queue: 'solo',
          games: 559,
          rank: RANK,
          stats: STATS,
          mainChampion: VELKOZ,
          overall: league ? overall : NO_OVERALL,
          axes: { benchmark: '2026.1', ranked: RANKED, league: league ? LEAGUE : null },
          topChampions: CHAMPIONS,
          highlights: [
            { kind: 'axis', view: 'ranked', axis: 'precision', value: 81 },
            { kind: 'champion', champion: { id: 'Nunu', name: 'Nunu e Willump' }, games: 20, winRate: 65 },
            { kind: 'pentakills', count: 3 },
          ],
        })
        card.player.position = 'jungle'
        Object.assign(body, { ranks: { solo: RANK, flex: null }, champions: CHAMPIONS, firstGame: '2026-02-22T12:00:00Z' })
        Object.assign(card, { roles: league ? PITBULL_ROLES : { ...PITBULL_ROLES, league: NO_ROLES.league }, ...JUNGLE })
        if (role === 'mid') {
          Object.assign(card, MID, {
            overall: league ? { value: null, status: 'few_games', position: 'mid', games: 1, peers: 5 } : NO_OVERALL,
            axes: { benchmark: '2026.1', ranked: MID_RANKED, league: league ? { ...LEAGUE, games: 1, position: 'mid' } : null },
          })
        } else if (role && role !== 'jungle') {
          // A role with too few ranked games: no ranked series there.
          Object.assign(card, {
            headlines: { ranked: [], league: [] },
            form: null,
            axes: { benchmark: '2026.1', ranked: { ...RANKED, games: 9, position: role, values: Object.fromEntries(Object.keys(RANKED.values).map((k) => [k, null])), missing: Object.fromEntries(Object.keys(RANKED.values).map((k) => [k, 'not_enough_games'])) }, league: null },
          })
        }
      }
      if (nickname === 'Bigode') {
        Object.assign(card, {
          status: 'ok',
          queue: 'solo',
          games: 120,
          rank: RANK,
          stats: STATS,
          axes: { benchmark: '2026.1', ranked: { ...RANKED, games: 120, position: 'mid' }, league: null },
          roles: { ranked: roleGames({ mid: [120, 66], top: [3, 1] }), league: NO_ROLES.league },
          headlines: { ranked: MID.headlines.ranked, league: [] },
          form: MID.form,
          byLength: null,
        })
        card.player.position = 'mid'
      }
      if (nickname === 'Jovi') {
        Object.assign(card, {
          status: 'ok',
          queue: 'solo',
          games: 80,
          rank: RANK,
          stats: STATS,
          axes: { benchmark: '2026.1', ranked: SUPPORT, league: null },
          highlights: [{ kind: 'axis', view: 'ranked', axis: 'vision', value: 82 }],
          roles: { ranked: roleGames({ support: [80, 44] }), league: NO_ROLES.league },
        })
        card.player.position = 'support'
      }
      if (nickname === 'Koba' && kobaLeague) {
        Object.assign(card, {
          overall: KOBA_OVERALL,
          axes: { benchmark: '2026.1', ranked: null, league: { ...LEAGUE, games: 7, position: 'mid' } },
          roles: { ranked: NO_ROLES.ranked, league: roleGames({ mid: [7, 4] }) },
        })
      }
    }
    await route.fulfill({ response, json: body })
  }))
  await page.route('**/api/players/*/details?*', (route) => {
    const view = new URL(route.request().url()).searchParams.get('view') === 'league' ? 'league' : 'ranked'
    return route.fulfill({ json: details(view) })
  })
  await page.route('**/api/players/*/games?*', (route) => {
    const view = new URL(route.request().url()).searchParams.get('view') === 'league' ? 'league' : 'ranked'
    return route.fulfill({ json: { view, games: GAMES[view], offset: 0, total: GAMES[view].length } })
  })
  await page.route('**/api/players/*/champions?*', (route) => {
    const url = route.request().url()
    const view = new URL(url).searchParams.get('view') === 'league' ? 'league' : 'ranked'
    const role = roleOf(url) || 'jungle'
    const champions = role === 'jungle' || role === 'mid' ? CHAMPION_TABLES[view][role] : []
    const games = champions.reduce((sum, c) => sum + c.games, 0)
    const status = games > 0 ? 'ok' : 'no_games'
    return route.fulfill({ json: { view, status, queue: view === 'ranked' ? 'solo' : null, position: role, games, champions, minChampionGames: view === 'ranked' ? 10 : 1 } })
  })
}
