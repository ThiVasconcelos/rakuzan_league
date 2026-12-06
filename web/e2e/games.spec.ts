import { type APIRequestContext, expect, type Page, type Route, test } from '@playwright/test'

// The admin's championship games in the series editor (design-manual →
// Panels, Games editor). The e2e server has no admin and no played series:
// /api/me, the season's first series result and the games endpoints are
// faked here, and the writes are checked by the request they send.

const AVATAR = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7'
const ADMIN = { user: { id: 1, discordId: '1', name: 'Admin', avatarUrl: AVATAR }, roles: ['admin'], player: null }
const QUEUE = { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [] }
const CHAMPIONS = ['Annie', 'Olaf', 'Galio', 'Twisted Fate', 'Xin Zhao', 'Urgot', 'LeBlanc', 'Vladimir', 'Fiddlesticks', 'Kayle']

interface SeasonSeries {
  id: number
  teamA: number
  teamB: number
  status: string
  scoreA: number | null
  scoreB: number | null
  winnerId: number | null
}

const answer = (route: Route, reply: Parameters<Route['fulfill']>[0]) => route.fulfill(reply).catch(() => {})

function overflow(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

interface Options {
  scoreB?: number // the series is won 2–scoreB by team A
  stored?: (series: SeasonSeries) => unknown[] // the games the API holds
  failing?: { on: boolean } // game list loads fail while on (dev mode loads twice)
}

// Opens round 1's first series, played 2–1, in the admin's series editor;
// returns its id, its teams and the bodies of the game writes.
async function openPlayedSeries(page: Page, request: APIRequestContext, { scoreB = 1, stored, failing }: Options = {}) {
  const sent: { call: string; body: unknown }[] = []
  const season = await (await request.get('/api/season')).json()
  const first = season.stages[0].series[0] as SeasonSeries
  Object.assign(first, { status: 'finished', scoreA: 2, scoreB, winnerId: first.teamA })
  await page.route('**/api/me', (route) => answer(route, { json: ADMIN }))
  await page.route('**/api/season', (route) => answer(route, { json: season }))
  await page.route('**/api/admin/**', (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'GET') {
      if (path.endsWith('/games'))
        return failing?.on
          ? answer(route, { status: 500, json: { error: 'internal' } })
          : answer(route, { json: { games: stored?.(first) ?? [] } })
      if (path === '/api/admin/champions')
        return answer(route, {
          json: { champions: CHAMPIONS.map((name, i) => ({ key: i + 1, id: name.replace(' ', ''), name })) },
        })
      if (path === '/api/admin/queue') return answer(route, { json: QUEUE })
      if (path === '/api/admin/tournament')
        return answer(route, { json: { mode: 'off', providerId: null, tournamentId: null, testTournamentId: null, codes: [] } })
      return answer(route, { json: { rosters: [], entries: [], users: [] } })
    }
    sent.push({ call: `${request.method()} ${path}`, body: request.postDataJSON() })
    if (request.method() === 'DELETE') return answer(route, { status: 204 })
    if (path.endsWith('/match')) return answer(route, { status: 404, json: { error: 'match_not_found' } })
    const body = request.postDataJSON()
    return answer(route, {
      json: {
        number: Number(path.split('/')[6]),
        source: 'manual',
        matchId: null,
        blueTeamId: body.blueTeamId,
        winnerTeamId: body.winnerTeamId,
        duration: body.duration,
        playedAt: '2026-12-12T22:00:00Z',
        players: body.players.map((p: { championId: number; teamId: number; playerId: number }) => ({
          ...p,
          nickname: `P${p.playerId}`,
          champion: { id: CHAMPIONS[p.championId - 1], name: CHAMPIONS[p.championId - 1] },
          killParticipation: 50,
          damageShare: 20,
        })),
      },
    })
  })
  await page.goto(`/admin?aba=jogos&serie=${first.id}`)
  const card = page.locator(`#serie-${first.id}`)
  await expect(card.getByRole('button', { name: 'Fechar' })).toHaveAttribute('aria-expanded', 'true')
  return { card, series: first, sent }
}

test('types a game from the post-game screen', async ({ page, request }) => {
  test.slow() // 70 fields to fill
  const { card, series, sent } = await openPlayedSeries(page, request)
  const games = card.getByRole('group', { name: 'Jogos do campeonato' })
  await expect(games.getByRole('button', { name: /^Jogo \d$/ })).toHaveCount(3)
  await expect(games.getByRole('button', { name: 'Jogo 1' })).toHaveAttribute('aria-pressed', 'true')
  expect(await overflow(page)).toBe(0)

  // Nothing typed: the form says what is missing and sends nothing.
  const form = card.getByRole('form', { name: 'Jogo 1' })
  await form.getByRole('button', { name: 'Salvar jogo' }).click()
  await expect(form.getByRole('alert')).toContainText('Complete os campos marcados')
  expect(sent).toHaveLength(0)

  await form.getByRole('group', { name: 'Vencedor' }).getByRole('button').first().click()
  await form.getByLabel('Duração').fill('32:15')
  const lines = form.locator('.games-edit__line')
  await expect(lines).toHaveCount(10)
  for (let i = 0; i < 10; i++) {
    const line = lines.nth(i)
    const player = line.locator('select')
    await player.selectOption({ index: (i % 5) + 1 })
    await line.getByLabel('Campeão').fill(CHAMPIONS[i])
    for (const [label, value] of [
      ['Abates', '2'],
      ['Mortes', '3'],
      ['Assist.', '4'],
      ['CS', '210'],
      ['Ouro', '12000'],
      ['Dano', '20000'],
      ['Visão', '25'],
    ])
      await line.getByLabel(label, { exact: true }).fill(value)
  }
  await form.getByRole('button', { name: 'Salvar jogo' }).click()
  await expect(form.getByRole('status')).toHaveText('Jogo 1 salvo')
  await expect(games.getByRole('button', { name: 'Jogo 1, salvo' })).toBeVisible()
  // The saved game stays open, prefilled.
  await expect(form.getByLabel('Duração')).toHaveValue('32:15')

  expect(sent).toHaveLength(1)
  expect(sent[0].call).toBe(`PUT /api/admin/series/${series.id}/games/1/scoreboard`)
  const body = sent[0].body as {
    blueTeamId: number
    winnerTeamId: number
    duration: number
    playedAt: null
    players: { teamId: number; position: string; championId: number; kills: number; gold: number }[]
  }
  expect(body).toMatchObject({ blueTeamId: series.teamA, winnerTeamId: series.teamA, duration: 1935, playedAt: null })
  expect(body.players).toHaveLength(10)
  expect(body.players[0]).toMatchObject({ teamId: series.teamA, position: 'top', championId: 1, kills: 2, gold: 12000 })
  expect(body.players[9]).toMatchObject({ teamId: series.teamB, position: 'support', championId: 10 })
  expect(await overflow(page)).toBe(0)
})

test('explains a match the Riot API cannot read', async ({ page, request }) => {
  const { card, sent } = await openPlayedSeries(page, request)
  await card.getByLabel('Anexar partida da Riot').fill('BR1_3310192592')
  await card.getByRole('button', { name: 'Anexar', exact: true }).click()
  await expect(card.getByRole('alert')).toHaveText(/A Riot não tem essa partida/)
  expect(sent.map((s) => s.call)).toEqual([expect.stringMatching(/\/games\/1\/match$/)])
  expect(sent[0].body).toEqual({ matchId: 'BR1_3310192592' })
  expect(await overflow(page)).toBe(0)
})

test('lists a game left beyond a corrected score and removes it', async ({ page, request }) => {
  // Played 2–1 with three games typed, then corrected to 2–0: game 3 stays
  // stored, uncounted.
  const { card, series, sent } = await openPlayedSeries(page, request, {
    scoreB: 0,
    stored: (s) => [
      { number: 3, source: 'manual', matchId: null, blueTeamId: s.teamA, winnerTeamId: s.teamA, duration: 1800, playedAt: '2026-12-12T22:00:00Z', players: [] },
    ],
  })
  const games = card.getByRole('group', { name: 'Jogos do campeonato' })
  await expect(games.getByRole('button', { name: /^Jogo \d/ })).toHaveCount(2)
  const ignored = card.getByRole('group', { name: 'Jogo 3' })
  await expect(ignored).toContainText('não conta mais: o resultado agora tem 2 jogos')
  expect(await overflow(page)).toBe(0)

  await ignored.getByRole('button', { name: 'Remover' }).click()
  await ignored.getByRole('button', { name: 'Remover jogo 3' }).click()
  await expect(card.getByRole('status').filter({ hasText: 'Jogo 3 removido' })).toBeVisible()
  await expect(ignored).toHaveCount(0)
  expect(sent.map((s) => s.call)).toEqual([`DELETE /api/admin/series/${series.id}/games/3`])
})

test('says a failed load and retries', async ({ page, request }) => {
  const failing = { on: true }
  const { card } = await openPlayedSeries(page, request, { failing })
  await expect(card.getByRole('alert')).toHaveText('Algo deu errado no servidor.')
  await expect(card.getByRole('form', { name: 'Jogo 1' })).toHaveCount(0)
  failing.on = false
  await card.getByRole('button', { name: 'Tentar de novo' }).click()
  await expect(card.getByRole('form', { name: 'Jogo 1' })).toBeVisible()
  expect(await overflow(page)).toBe(0)
})

test('names the game in the activity log', async ({ page, request }) => {
  const season = await (await request.get('/api/season')).json()
  const first = season.stages[0].series[0] as SeasonSeries
  const entry = (id: number, action: string, detail: unknown) => ({
    id,
    user: { id: 1, name: 'Admin' },
    action,
    subject: `series:${first.id}`,
    detail,
    createdAt: '2026-12-12T23:00:00Z',
  })
  await page.route('**/api/me', (route) => answer(route, { json: ADMIN }))
  await page.route('**/api/admin/**', (route) => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/admin/audit')
      return answer(route, {
        json: {
          entries: [
            entry(3, 'series.game.delete', { game: 3 }),
            entry(2, 'series.game.match', { game: 1, matchId: 'BR1_3310192592' }),
            entry(1, 'series.game.scoreboard', { game: 2, scoreboard: {} }),
          ],
        },
      })
    if (path === '/api/admin/queue') return answer(route, { json: QUEUE })
    return answer(route, { json: { rosters: [] } })
  })
  await page.goto('/admin?aba=atividade')
  const lines = page.locator('.audit__what')
  await expect(lines).toHaveCount(3)
  await expect(lines.nth(0)).toContainText('removeu o jogo 3 ·')
  await expect(lines.nth(1)).toContainText('anexou uma partida da Riot ao jogo 1 · BR1_3310192592 ·')
  await expect(lines.nth(2)).toContainText('salvou o jogo 2 ·')
  expect(await overflow(page)).toBe(0)
})
