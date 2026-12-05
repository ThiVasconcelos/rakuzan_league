import { type APIRequestContext, expect, type Page, type Route, test } from '@playwright/test'

// MVP polls on the home page (design-manual → MVP poll), on every project.
// The e2e server records no results, so it opens no poll: the results of
// round 1, the polls, the ballots and the votes are faked here, on top of
// the real seeded season and rosters.

const AVATAR = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7'
const USER = { id: 1, discordId: '1', name: 'Tester', avatarUrl: AVATAR }
const MINUTE = 60_000

interface Series {
  id: number
  teamA: number
  teamB: number
}

interface Stage {
  id: number
  kind: string
  number: number
  series: Series[]
}

interface Player {
  id: number
  slug: string
  nickname: string
  position: string | null
  team: { id: number } | null
}

// What the fakes are built from: round 1 (Já Deu Gala × Mandioquinha Palha
// first, then Muxxi e Koitados × Kono, then Geralmente é Noob × Acchetta),
// the final, and the rostered players.
interface League {
  round1: Stage
  final: Stage
  players: Player[]
}

async function league(request: APIRequestContext): Promise<League> {
  const season = await (await request.get('/api/season')).json()
  const { players } = await (await request.get('/api/players')).json()
  return {
    round1: season.stages.find((s: Stage) => s.kind === 'round' && s.number === 1),
    final: season.stages.find((s: Stage) => s.kind === 'final'),
    players,
  }
}

// Round 1 played in full: every series finished with team A winning 2–1.
async function withRound1Played(page: Page) {
  await page.route('**/api/season', async (route) => {
    const response = await route.fetch()
    const season = await response.json()
    const round = season.stages.find((s: Stage) => s.kind === 'round' && s.number === 1)
    for (const s of round.series) Object.assign(s, { status: 'finished', scoreA: 2, scoreB: 1, winnerId: s.teamA })
    season.progress.closed = 3
    await route.fulfill({ response, json: season })
  })
}

function candidatesOf(lg: League, teamIds: number[], votes?: Record<string, number>) {
  return lg.players
    .filter((p) => p.team && teamIds.includes(p.team.id))
    .toSorted((a, b) => a.team!.id - b.team!.id || a.nickname.localeCompare(b.nickname))
    .map((p) => ({
      playerId: p.id,
      nickname: p.nickname,
      slug: p.slug,
      teamId: p.team!.id,
      ...(p.position && { position: p.position }),
      ...(votes && { votes: votes[p.nickname] ?? 0 }),
    }))
}

function player(lg: League, nickname: string): Player {
  return lg.players.find((p) => p.nickname === nickname)!
}

// A poll as the API returns it. Closed when votes are given: they make the
// result.
function pollOf(
  lg: League,
  init: { id: number; scope: string; stageId?: number; seriesId?: number; teamIds: number[] },
  state: { closesIn?: number; myVote?: string; votes?: Record<string, number> } = {},
) {
  const closed = state.votes !== undefined
  const candidates = candidatesOf(lg, init.teamIds, state.votes)
  const total = candidates.reduce((sum, c) => sum + (c.votes ?? 0), 0)
  const most = Math.max(...candidates.map((c) => c.votes ?? 0))
  return {
    ...init,
    openedAt: new Date(Date.now() - 60 * MINUTE).toISOString(),
    closesAt: new Date(Date.now() + (closed ? -MINUTE : (state.closesIn ?? 0))).toISOString(),
    closed,
    ...(state.myVote && { myVote: player(lg, state.myVote).id }),
    result: closed ? { votes: total, winners: most > 0 ? candidates.filter((c) => c.votes === most) : [] } : null,
    candidates,
  }
}

type FakePoll = ReturnType<typeof pollOf>

// Serves the polls list and each poll's ballot from polls, which tests
// change as the faked server would.
async function servePolls(page: Page, polls: FakePoll[]) {
  await page.route('**/api/mvp/polls', (route) =>
    // The list has no ballots: undefined leaves them out of the JSON.
    route.fulfill({ json: { polls: polls.map((poll) => ({ ...poll, candidates: undefined })) } }),
  )
  await page.route('**/api/mvp/polls/*', (route) => {
    const id = Number(new URL(route.request().url()).pathname.split('/').pop())
    const poll = polls.find((p) => p.id === id)
    return poll ? route.fulfill({ json: poll }) : route.fulfill({ status: 404, json: { error: 'poll_not_found' } })
  })
}

async function signedIn(page: Page) {
  await page.route('**/api/me', (route) => route.fulfill({ json: { user: USER, roles: [], player: null } }))
}

function overflow(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

// Answers one method of a route and lets the others through.
function on(method: string, handler: (route: Route) => Promise<void>) {
  return (route: Route) => (route.request().method() === method ? handler(route) : route.fallback())
}

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

test('shows an open poll with its countdown and signs a visitor in to vote', async ({ page, request }) => {
  const lg = await league(request)
  const [jdgMdp] = lg.round1.series
  const poll = pollOf(
    lg,
    { id: 11, scope: 'series', stageId: lg.round1.id, seriesId: jdgMdp.id, teamIds: [jdgMdp.teamA, jdgMdp.teamB].toSorted((a, b) => a - b) },
    { closesIn: (23 * 60 + 12) * MINUTE - 30_000 },
  )
  await withRound1Played(page)
  await servePolls(page, [poll])
  let signedInNow = false
  await page.route('**/api/me', (route) =>
    signedInNow
      ? route.fulfill({ json: { user: USER, roles: [], player: null } })
      : route.fulfill({ status: 401, json: { error: 'unauthorized' } }),
  )
  // Discord's round trip: the server signs the user in and lands on the home page.
  await page.route('**/api/auth/discord/login', (route) => {
    signedInNow = true
    return route.fulfill({ contentType: 'text/html', body: "<script>location.replace('/')</script>" })
  })

  await page.goto('/')
  const card = page.locator('#schedule .series').first()
  const strip = card.locator('.mvp-strip')
  await expect(strip).toContainText('MVP da série')
  await expect(strip.getByRole('timer')).toHaveText('Encerra em 23 h 12 min')
  // Only the played series with a poll gets a strip; the round has no poll yet.
  await expect(page.locator('#schedule .mvp-strip')).toHaveCount(1)
  expect(await overflow(page)).toBe(0)

  await strip.getByRole('button', { name: 'Votar no MVP' }).click()
  await expect(page).toHaveURL(/\/\?mvp=11$/)
  const ballot = page.getByRole('dialog', { name: 'MVP da série' })
  await expect(ballot).toBeVisible()
  await expect(ballot).toContainText('Os votos aparecem quando a votação encerrar')
  const gate = ballot.getByRole('region', { name: 'Entre para votar' })
  await expect(gate.getByRole('link', { name: 'Entrar com Discord' })).toHaveAttribute('href', '/api/auth/discord/login')
  const candidates = ballot.getByRole('list', { name: 'Candidatos' })
  await expect(candidates.getByRole('listitem')).toHaveCount(poll.candidates.length)
  await expect(candidates.getByRole('link', { name: 'Gala' })).toHaveAttribute('href', `/jogadores/${player(lg, 'Gala').id}-${player(lg, 'Gala').slug}`)
  await expect(ballot.getByRole('button', { name: /^Votar em/ })).toHaveCount(0)
  expect(await overflow(page)).toBe(0)

  // Back from Discord, the ballot opens again, now with its vote buttons.
  await gate.getByRole('link', { name: 'Entrar com Discord' }).click()
  await expect(page).toHaveURL(/\/\?mvp=11$/)
  await expect(ballot.getByRole('button', { name: 'Votar em Gala' })).toBeVisible()
  await expect(ballot.getByRole('region', { name: 'Entre para votar' })).toHaveCount(0)

  await ballot.getByRole('button', { name: 'Fechar' }).click()
  await expect(ballot).toBeHidden()
  await expect(page).toHaveURL(/\/$/)
})

test('votes, then changes the vote, from the round block', async ({ page, request }) => {
  const lg = await league(request)
  const teamIds = lg.round1.series.flatMap((s) => [s.teamA, s.teamB]).toSorted((a, b) => a - b)
  const poll = pollOf(lg, { id: 21, scope: 'round', stageId: lg.round1.id, teamIds }, { closesIn: 40 * MINUTE })
  const polls = [poll]
  await withRound1Played(page)
  await signedIn(page)
  await servePolls(page, polls)
  const sent: unknown[] = []
  await page.route('**/api/mvp/polls/21/vote', on('POST', async (route) => {
    const body = route.request().postDataJSON()
    expect(route.request().headers()['content-type']).toBe('application/json')
    sent.push(body)
    polls[0] = { ...poll, myVote: body.playerId }
    await route.fulfill({ json: polls[0] })
  }))

  await page.goto('/')
  const strip = page.locator('#schedule .stage').first().locator('.mvp-strip--stage')
  await expect(strip).toContainText('MVP da rodada 1')
  await expect(strip.getByRole('timer')).toHaveText('Encerra em 40 min')
  await strip.getByRole('button', { name: 'Votar no MVP' }).click()

  const ballot = page.getByRole('dialog', { name: 'MVP da rodada 1' })
  const candidates = ballot.getByRole('list', { name: 'Candidatos' })
  // Six teams, each starting its own group.
  await expect(candidates.locator('.ballot-row--team')).toHaveCount(5)
  await ballot.getByRole('button', { name: 'Votar em Pitbull' }).click()
  const pitbull = ballot.getByRole('button', { name: 'Seu voto: Pitbull' })
  await expect(pitbull).toHaveAttribute('aria-pressed', 'true')
  await expect(ballot.getByRole('status')).toHaveText('Voto registrado: Pitbull.')
  await expect(candidates.locator('.ballot-row--chosen')).toContainText('Pitbull')
  expect(await overflow(page)).toBe(0)

  await ballot.getByRole('button', { name: 'Votar em Gala' }).click()
  await expect(ballot.getByRole('button', { name: 'Seu voto: Gala' })).toHaveAttribute('aria-pressed', 'true')
  await expect(ballot.getByRole('button', { name: 'Votar em Pitbull' })).toHaveAttribute('aria-pressed', 'false')
  expect(sent).toEqual([{ playerId: player(lg, 'Pitbull').id }, { playerId: player(lg, 'Gala').id }])

  await page.keyboard.press('Escape')
  await expect(ballot).toBeHidden()
  await expect(strip).toContainText('Seu voto: Gala')
  await expect(strip.getByRole('button', { name: 'Mudar voto' })).toBeVisible()
})

test('says why a vote failed', async ({ page, request }) => {
  const lg = await league(request)
  const [jdgMdp] = lg.round1.series
  const teamIds = [jdgMdp.teamA, jdgMdp.teamB].toSorted((a, b) => a - b)
  await withRound1Played(page)
  await signedIn(page)
  await servePolls(page, [pollOf(lg, { id: 12, scope: 'series', seriesId: jdgMdp.id, teamIds }, { closesIn: 5 * MINUTE })])
  await page.route('**/api/mvp/polls/12/vote', on('POST', (route) =>
    route.fulfill({ status: 409, json: { error: 'poll_closed' } }),
  ))

  await page.goto('/?mvp=12')
  const ballot = page.getByRole('dialog', { name: 'MVP da série' })
  await ballot.getByRole('button', { name: 'Votar em Gala' }).click()
  await expect(ballot.getByRole('status')).toHaveText('A votação já encerrou.')
  await expect(ballot.getByRole('button', { name: 'Votar em Gala' })).toHaveAttribute('aria-pressed', 'false')
})

test('shows the winners once polls close, and every vote in the ballot', async ({ page, request }) => {
  const lg = await league(request)
  const [jdgMdp, mkoiKono, genAcc] = lg.round1.series
  const pair = (s: Series) => [s.teamA, s.teamB].toSorted((a, b) => a - b)
  const allTeams = [...new Set(lg.players.flatMap((p) => (p.team ? [p.team.id] : [])))].toSorted((a, b) => a - b)
  await withRound1Played(page)
  await signedIn(page)
  await servePolls(page, [
    pollOf(lg, { id: 31, scope: 'series', seriesId: jdgMdp.id, teamIds: pair(jdgMdp) }, { votes: { Gala: 7, Kyppe: 4, Sato: 1 }, myVote: 'Kyppe' }),
    pollOf(lg, { id: 32, scope: 'series', seriesId: mkoiKono.id, teamIds: pair(mkoiKono) }, { votes: {} }),
    pollOf(lg, { id: 33, scope: 'series', seriesId: genAcc.id, teamIds: pair(genAcc) }, { votes: { Pitbull: 3, Leo: 3 } }),
    pollOf(lg, { id: 34, scope: 'season', teamIds: allTeams }, { votes: { Pitbull: 9, Gala: 6 } }),
  ])

  await page.goto('/')
  const cards = page.locator('#schedule .series')
  const won = cards.nth(0).locator('.mvp-strip')
  await expect(won.getByRole('link', { name: 'Gala' })).toHaveAttribute('href', `/jogadores/${player(lg, 'Gala').id}-${player(lg, 'Gala').slug}`)
  await expect(won).toContainText('7 de 12 votos')
  await expect(cards.nth(1).locator('.mvp-strip')).toContainText('Ninguém votou.')
  await expect(cards.nth(1).locator('.mvp-strip').getByRole('button')).toHaveCount(0)
  const tie = cards.nth(2).locator('.mvp-strip')
  await expect(tie.locator('.mvp-winner')).toHaveCount(2)
  await expect(tie.getByRole('link', { name: 'Pitbull' })).toBeVisible()
  await expect(tie.getByRole('link', { name: 'Leo' })).toBeVisible()
  await expect(tie).toContainText('3 de 6 votos cada')
  const season = page.locator('#playoffs .mvp-strip--stage')
  await expect(season).toContainText('MVP da temporada')
  await expect(season).toContainText('Pitbull')
  expect(await overflow(page)).toBe(0)

  await won.getByRole('button', { name: 'Ver votos' }).click()
  const ballot = page.getByRole('dialog', { name: 'MVP da série' })
  await expect(ballot).toContainText('Encerrada · 12 votos')
  const rows = ballot.getByRole('list', { name: 'Candidatos' }).getByRole('listitem')
  await expect(rows.first()).toContainText('Gala')
  await expect(rows.first()).toContainText('MVP, 7 votos')
  await expect(rows.nth(1)).toContainText('Kyppe')
  await expect(rows.nth(1)).toContainText('Seu voto')
  await expect(ballot.getByRole('button', { name: /^Votar/ })).toHaveCount(0)
  expect(await overflow(page)).toBe(0)
})

test('brings the result in when an open poll closes on the page', async ({ page, request }) => {
  const lg = await league(request)
  const [jdgMdp] = lg.round1.series
  const init = { id: 41, scope: 'series', seriesId: jdgMdp.id, teamIds: [jdgMdp.teamA, jdgMdp.teamB].toSorted((a, b) => a - b) }
  const polls = [pollOf(lg, init, { closesIn: 2 * MINUTE })]
  await page.clock.install()
  await withRound1Played(page)
  await signedIn(page)
  await servePolls(page, polls)

  await page.goto('/')
  const strip = page.locator('#schedule .series').first().locator('.mvp-strip')
  await expect(strip.getByRole('timer')).toHaveText('Encerra em 2 min')
  polls[0] = pollOf(lg, init, { votes: { Kyppe: 2 } })
  await page.clock.fastForward('03:00')
  await expect(strip).toContainText('2 de 2 votos')
  await expect(strip.getByRole('link', { name: 'Kyppe' })).toBeVisible()
})

test('reads the result again when the read at closing fails', async ({ page, request }) => {
  const lg = await league(request)
  const [jdgMdp] = lg.round1.series
  const init = { id: 42, scope: 'series', seriesId: jdgMdp.id, teamIds: [jdgMdp.teamA, jdgMdp.teamB].toSorted((a, b) => a - b) }
  const polls = [pollOf(lg, init, { closesIn: 2 * MINUTE })]
  await page.clock.install()
  await withRound1Played(page)
  await signedIn(page)
  await servePolls(page, polls)

  await page.goto('/')
  const strip = page.locator('#schedule .series').first().locator('.mvp-strip')
  await expect(strip.getByRole('timer')).toHaveText('Encerra em 2 min')
  // A deploy restarts the API right as the poll closes: that read fails.
  let down = true
  let failed = 0
  await page.route('**/api/mvp/polls', (route) => {
    if (!down) return route.fallback()
    failed++
    return route.fulfill({ status: 502, body: '' })
  })
  polls[0] = pollOf(lg, init, { votes: { Kyppe: 2 } })
  await page.clock.fastForward('02:30')
  await expect.poll(() => failed).toBeGreaterThan(0)
  await expect(strip.getByRole('timer')).toHaveText('Encerrando…')

  down = false
  await page.clock.fastForward('00:15')
  await expect(strip).toContainText('2 de 2 votos')
})

// A phone on its side: the dialog is as short as the screen.
const SHORT = { width: 844, height: 390 }

test('reaches the candidates on a short screen', async ({ page, request }) => {
  const lg = await league(request)
  const [jdgMdp] = lg.round1.series
  const teamIds = [jdgMdp.teamA, jdgMdp.teamB].toSorted((a, b) => a - b)
  await page.setViewportSize(SHORT)
  await withRound1Played(page)
  await page.route('**/api/me', (route) => route.fulfill({ status: 401, json: { error: 'unauthorized' } }))
  await servePolls(page, [pollOf(lg, { id: 13, scope: 'series', seriesId: jdgMdp.id, teamIds }, { closesIn: 90 * MINUTE })])

  await page.goto('/?mvp=13')
  const ballot = page.getByRole('dialog', { name: 'MVP da série' })
  await expect(ballot.getByRole('region', { name: 'Entre para votar' })).toBeVisible()
  // Under the sign-in block, every candidate scrolls into full view, and
  // the close button stays on screen.
  const rows = ballot.getByRole('list', { name: 'Candidatos' }).getByRole('listitem')
  for (const row of [rows.first(), rows.last()]) {
    await row.scrollIntoViewIfNeeded()
    await expect(row).toBeInViewport({ ratio: 1 })
  }
  await expect(ballot.getByRole('button', { name: 'Fechar' })).toBeInViewport({ ratio: 1 })
  expect(await overflow(page)).toBe(0)
})

test('keeps the focus in the ballot while its candidates load', async ({ page, request }) => {
  const lg = await league(request)
  const [jdgMdp] = lg.round1.series
  const teamIds = [jdgMdp.teamA, jdgMdp.teamB].toSorted((a, b) => a - b)
  await page.setViewportSize(SHORT)
  await withRound1Played(page)
  await signedIn(page)
  await servePolls(page, [pollOf(lg, { id: 14, scope: 'series', seriesId: jdgMdp.id, teamIds }, { closesIn: 90 * MINUTE })])
  // The candidates come a moment after the dialog opens, on its skeleton.
  await page.route('**/api/mvp/polls/14', async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 500))
    await route.fallback()
  })

  await page.goto('/')
  const open = page.locator('#schedule .series').first().locator('.mvp-strip').getByRole('button', { name: 'Votar no MVP' })
  await open.focus()
  await page.keyboard.press('Enter')
  const ballot = page.getByRole('dialog', { name: 'MVP da série' })
  await expect(ballot.getByRole('button', { name: 'Votar em Gala' })).toBeVisible()
  expect(await page.evaluate(() => document.activeElement?.closest('dialog[open]') !== null)).toBe(true)
})
