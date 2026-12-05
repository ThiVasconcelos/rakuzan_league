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

type Metric = [key: string, value: number, unit: string, agg: string, score: number]
const axis = (score: number, kind: string, games: number, small: boolean, metrics: Metric[]) => ({
  score,
  kind,
  games,
  small,
  metrics: metrics.map(([key, value, unit, agg, s]) => ({ key, value, unit, agg, score: s })),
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
    farming: axis(74, 'standard', 200, false, [['csPerMin', 8.3, 'perMin', 'median', 74]]),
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
    farming: null,
    gold: axis(64, 'standard', 80, false, [['goldPerMin', 318.4, 'perMin', 'median', 64]]),
    vision: axis(82, 'standard', 80, false, [['visionPerMin', 3.1, 'perMin', 'median', 82]]),
  },
  missing: { farming: 'not_applicable' },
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

const stat = (key: string, agg: string, unit: string, value: number, reference: number | null, axisKey: string | null = null, perGame: number | null = null) => ({
  key,
  agg,
  unit,
  value,
  perGame,
  games: 198,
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
      { key: 'vision', stats: [stat('visionPerMin', typ, 'perMin', 0.95, 0.87, 'vision')] },
      { key: 'objectives', stats: [stat('dragonTakedowns', typ, 'count', 1.5, 1.2)] },
      { key: 'early', stats: [stat('csAt10', typ, 'count', 60.5, 67.5, 'earlyGame')] },
    ],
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
  timeline: league ? null : { goldDiff10: -534, csDiff10: 2, xpDiff10: -86, goldDiff15: null, csDiff15: null, xpDiff15: null },
})
export const GAMES = { ranked: [0, 1, 2].map((i) => game(i, false)), league: [0, 1].map((i) => game(i, true)) }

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

// The server's own shapes until it carries v2 (no Nota, no series): a
// no-op once it does.
export function v2List(body: { players: { overall?: unknown }[] }) {
  for (const p of body.players) p.overall ??= NO_OVERALL
}
export function v2Profile(body: { card?: { overall?: unknown; axes?: object } }) {
  const card = body.card
  if (!card) return
  card.overall ??= NO_OVERALL
  if (!card.axes || !('benchmark' in card.axes)) card.axes = { benchmark: '2026.1', ranked: null, league: null }
}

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
      if (p.nickname === 'Pitbull')
        Object.assign(p, { status: 'ok', position: 'jungle', queue: 'solo', rank: RANK, stats: STATS, mainChampion: VELKOZ, overall: league ? overall : NO_OVERALL })
      if (p.nickname === 'Bigode') Object.assign(p, { status: 'ok', position: 'mid', queue: 'solo', rank: RANK, stats: STATS })
      if (p.nickname === 'Jovi') Object.assign(p, { status: 'ok', position: 'support', queue: 'solo', rank: RANK, stats: STATS })
      if (p.nickname === 'Koba' && kobaLeague) p.overall = KOBA_OVERALL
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
    const response = await route.fetch()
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
      }
      if (nickname === 'Bigode') {
        Object.assign(card, {
          status: 'ok',
          queue: 'solo',
          games: 120,
          rank: RANK,
          stats: STATS,
          axes: { benchmark: '2026.1', ranked: { ...RANKED, games: 120, position: 'mid' }, league: null },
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
        })
        card.player.position = 'support'
      }
      if (nickname === 'Koba' && kobaLeague) {
        Object.assign(card, {
          overall: KOBA_OVERALL,
          axes: { benchmark: '2026.1', ranked: null, league: { ...LEAGUE, games: 7, position: 'mid' } },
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
    return route.fulfill({ json: { view, games: GAMES[view] } })
  })
}
