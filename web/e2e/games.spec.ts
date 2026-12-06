import { type APIRequestContext, expect, type Page, type Route, test } from '@playwright/test'

// The admin's championship games in the series editor (design-manual →
// Panels, Games editor). The e2e server has no admin and no played series:
// /api/me, the season's first series result and the games endpoints are
// faked here, and the writes are checked by the request they send.

const AVATAR = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7'
const ADMIN = { user: { id: 1, discordId: '1', name: 'Admin', avatarUrl: AVATAR }, roles: ['admin'], player: null }
const QUEUE = { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] }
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

// The public game page (docs/players.md, Stats views; design-manual → Game
// page): a typed game and a Riot one of round 1's first series, faked.
async function fakeSeriesGames(page: Page, request: APIRequestContext) {
  const season = await (await request.get('/api/season')).json()
  const first = season.stages[0].series[0] as SeasonSeries & { games: number }
  Object.assign(first, { status: 'finished', scoreA: 2, scoreB: 1, winnerId: first.teamA, games: 2 })
  const team = (id: number) => season.teams.find((t: { id: number }) => t.id === id)
  const lanes = ['top', 'jungle', 'mid', 'bot', 'support']
  const game = (number: number, blue: number) => ({
    number,
    source: number === 1 ? 'manual' : 'riot',
    matchId: number === 1 ? null : 'BR1_1',
    blueTeamId: blue,
    winnerTeamId: blue,
    duration: 1964,
    playedAt: '2026-12-12T21:40:00Z',
    players: [first.teamA, first.teamB].flatMap((tid, side) =>
      team(tid).roster.slice(0, 5).map((r: { playerId: number; nickname: string }, i: number) => ({
        playerId: r.playerId,
        nickname: r.nickname,
        teamId: tid,
        position: lanes[i],
        champion: { id: CHAMPIONS[i + 5 * side].replace(' ', ''), name: CHAMPIONS[i + 5 * side] },
        kills: 2 + i,
        deaths: 3,
        assists: 4,
        cs: 200 - 30 * side,
        gold: 10000 - 1200 * side,
        damage: 15000 - 3000 * side,
        visionScore: 20,
        killParticipation: side ? null : 60,
        damageShare: side ? null : 20,
      })),
    ),
  })
  await page.route('**/api/season', (route) => answer(route, { json: season }))
  // The rosters by lane for the preview: roster order is top … support;
  // team A's top has championship games, a Nota and a rank; team B has
  // no support.
  const list = await (await request.get('/api/players')).json()
  for (const tid of [first.teamA, first.teamB]) {
    team(tid).roster.forEach((r: { playerId: number }, i: number) => {
      const p = list.players.find((x: { id: number }) => x.id === r.playerId)
      if (!p) return
      p.position = tid === first.teamB && i === 4 ? null : lanes[i]
      if (tid === first.teamA && i === 0)
        Object.assign(p, {
          rank: { tier: 'DIAMOND', division: 'I', lp: 25, wins: 100, losses: 90 },
          overall: { value: 72, status: 'ok', position: 'top', games: 3, peers: 4 },
          role: { position: 'top', source: 'league', games: 3, wins: 2, share: 100, champion: { id: 'Garen', name: 'Garen' }, also: null },
        })
    })
  }
  await page.route('**/api/players', (route) => answer(route, { json: list }))
  // Game 2's standouts: team B's top won it, team A's jungle stood out losing.
  const games = [
    { ...game(1, first.teamA), standouts: null },
    { ...game(2, first.teamB), standouts: { win: { playerId: team(first.teamB).roster[0].playerId, score: 1.42 }, loss: { playerId: team(first.teamA).roster[1].playerId, score: 1.1 } } },
  ]
  await page.route(`**/api/series/${first.id}/games`, (route) => answer(route, { json: { games, standoutsHidden: null } }))
  return { first, a: team(first.teamA), b: team(first.teamB), games }
}

test('shows a championship game lane by lane, from the series card', async ({ page, request }) => {
  const { first, a, b } = await fakeSeriesGames(page, request)
  await page.goto('/#schedule')
  await page.getByRole('link', { name: 'Ver os 2 jogos' }).first().click()
  await expect(page).toHaveURL(new RegExp(`/jogos/${first.id}$`))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(`${a.name} × ${b.name}`)
  await expect(page.getByText('Rodada 1')).toBeVisible()
  // The preview: both rosters lane by lane, championship data and the rank as text.
  const preview = page.getByRole('region', { name: 'Prévia rota a rota' })
  await expect(preview.locator('.lane')).toHaveCount(5)
  const topLane = preview.locator('.lane').first()
  await expect(topLane.getByRole('link', { name: a.roster[0].nickname })).toHaveAttribute('href', new RegExp(`/jogadores/${a.roster[0].playerId}-`))
  await expect(topLane).toContainText('Diamante I · 25 PDL')
  await expect(topLane).toContainText('Nota72')
  await expect(topLane).toContainText('3 jogos · 2V')
  await expect(topLane).toContainText('Garen')
  await expect(topLane).toContainText('Sem ranque') // team B's top: no rank, no championship game yet
  await expect(topLane).toContainText('Sem jogos do campeonato nesta função ainda')
  await expect(preview.locator('.lane').last()).toContainText('Sem titular nesta rota') // nobody at support on team B
  const tabs = page.getByRole('group', { name: 'Jogo da série' })
  await expect(tabs.getByRole('button', { name: 'Jogo 1' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText('Placar digitado pelo admin')).toBeVisible()
  await expect(page.getByText(`Lado azul · ${a.name}`)).toBeVisible()

  // Game 2 in the URL: team B on the blue side, the win chip beside it.
  await tabs.getByRole('button', { name: 'Jogo 2' }).click()
  await expect(page).toHaveURL(/[?&]jogo=2$/)
  await expect(page.getByText('Partida lida da Riot')).toBeVisible()
  await expect(page.getByText(`Lado azul · ${b.name}`)).toBeVisible()
  await expect(page.getByText(`Lado vermelho · ${a.name}`)).toBeVisible()
  const top = page.getByRole('region', { name: 'Jogo 2' }).locator('.lane').first()
  await expect(top).toContainText('Top')
  await expect(top).toContainText('Urgot') // team B's top, blue
  await expect(top).toContainText('Annie') // team A's top, red
  await expect(top.getByRole('link', { name: b.roster[0].nickname })).toHaveAttribute('href', new RegExp(`/jogadores/${b.roster[0].playerId}$`))
  // Team B's typed line has no share; the differences read from each side.
  await expect(top).toContainText('não registrado')
  await expect(top).toContainText('-1,2 mil ouro · -30 CS · -3 mil dano')
  await expect(top).toContainText('+1,2 mil ouro · +30 CS · +3 mil dano')
  await expect(page.getByText(`Totais · ${b.name}`)).toBeVisible()
  await expect(page.getByText(`Totais · ${a.name}`)).toBeVisible()
  // The standouts: a chip on each line, the pair in a line above the lanes.
  await expect(top.getByText('Destaque da vitória')).toHaveAttribute('title', '1,42× a média da liga na posição, pelas linhas deste jogo.')
  await expect(page.getByRole('region', { name: 'Jogo 2' }).locator('.lane').nth(1).getByText('Destaque da derrota')).toBeVisible()
  await expect(page.getByText(`Destaque da vitória: ${b.roster[0].nickname} · Destaque da derrota: ${a.roster[1].nickname}`)).toBeVisible()
  expect(await overflow(page)).toBe(0)
  await page.setViewportSize({ width: 320, height: 700 })
  expect(await overflow(page)).toBe(0)
  await expect(page.locator('.game-page__bar').getByRole('link', { name: 'Jogos' })).toHaveAttribute('href', '/#schedule')
})

test('withholds the standouts while the series MVP poll is open', async ({ page, request }) => {
  const { first, games } = await fakeSeriesGames(page, request)
  await page.route(`**/api/series/${first.id}/games`, (route) =>
    answer(route, { json: { games: games.map((g) => ({ ...g, standouts: null })), standoutsHidden: 'poll_open' } }),
  )
  await page.goto(`/jogos/${first.id}?jogo=2`)
  await expect(page.getByText('Os destaques da vitória e da derrota aparecem quando a votação de MVP da série fechar.')).toBeVisible()
  await expect(page.getByText('Destaque da vitória')).toHaveCount(0)
})

test('says when a series has no game yet, and when it does not exist', async ({ page, request }) => {
  const season = await (await request.get('/api/season')).json()
  const first = season.stages[0].series[0] as SeasonSeries
  await page.route(`**/api/series/${first.id}/games`, (route) => answer(route, { json: { games: [], standoutsHidden: null } }))
  await page.goto(`/jogos/${first.id}`)
  await expect(page.getByText('Nenhum jogo registrado nesta série ainda.')).toBeVisible()
  await page.goto('/jogos/999')
  await expect(page.getByText('Série não encontrada.')).toBeVisible()
  expect(await overflow(page)).toBe(0)
})

// A game file (docs/league_rules.md, Game files): dropped on a game, the
// preview shows what the server read; Confirm stores it; a problem holds
// Confirm back and names the Riot ID.
test('reads a game file, previews it and stores it on confirm', async ({ page, request }) => {
  const { card, series, sent } = await openPlayedSeries(page, request)
  const season = await (await request.get('/api/season')).json()
  const roster = (id: number) => season.teams.find((t: { id: number }) => t.id === id).roster as { playerId: number; nickname: string }[]
  const lanes = ['top', 'jungle', 'mid', 'bot', 'support']
  const players = [series.teamA, series.teamB].flatMap((tid, side) =>
    roster(tid).slice(0, 5).map((r, i) => ({
      playerId: r.playerId, nickname: r.nickname, teamId: tid, position: lanes[i], champion: { id: CHAMPIONS[i + 5 * side].replace(' ', ''), name: CHAMPIONS[i + 5 * side] },
      kills: 2 + i, deaths: 3, assists: 4, cs: 200, gold: 10000, damage: 15000, visionScore: 20, killParticipation: 60, damageShare: 20,
    })),
  )
  const game = { number: 1, source: 'manual', matchId: null, blueTeamId: series.teamA, winnerTeamId: series.teamA, duration: 1935, playedAt: '2026-12-12T22:00:00Z', players }
  const calls: string[] = []
  await page.route('**/api/admin/series/*/games/*/file*', (route) => {
    const url = new URL(route.request().url())
    const body = route.request().postDataJSON() as { gameId: number }
    calls.push(`${url.pathname}${url.search} ${body.gameId}`)
    const stranger = body.gameId === 7002
    const problems = stranger ? [{ code: 'unknown_player', riotId: 'Stranger#BR1' }] : []
    if (url.searchParams.get('preview') === '1') return answer(route, { json: { game, problems, saved: false } })
    if (stranger) return answer(route, { status: 409, json: { error: 'game_file_mismatch', problems } })
    return answer(route, { json: { game, problems: [], saved: true } })
  })
  const games = card.getByRole('group', { name: 'Jogos do campeonato' })
  const file = (gameId: number) => ({ name: `rakuzan-partida-${gameId}.json`, mimeType: 'application/json', buffer: Buffer.from(JSON.stringify({ gameId, participants: [] })) })

  // Not a match: said under the zone, nothing sent.
  await card.getByLabel('Escolher o arquivo do jogo 1').setInputFiles({ name: 'foto.json', mimeType: 'application/json', buffer: Buffer.from('not json') })
  await expect(card.getByRole('alert')).toContainText('não é uma partida exportada')
  expect(calls).toHaveLength(0)

  // A good file: the preview, then Confirm stores it.
  await card.getByLabel('Escolher o arquivo do jogo 1').setInputFiles(file(7001))
  const preview = card.getByRole('group', { name: 'Prévia de rakuzan-partida-7001.json' })
  await expect(preview).toContainText('Duração: 32:15')
  await expect(preview.getByRole('table').getByRole('row')).toHaveCount(11)
  await expect(preview).toContainText(roster(series.teamA)[0].nickname)
  await preview.getByRole('button', { name: 'Confirmar jogo 1' }).click()
  await expect(card.getByRole('status').filter({ hasText: 'Jogo 1 salvo pelo arquivo' })).toBeVisible()
  await expect(games.getByRole('button', { name: 'Jogo 1, salvo' })).toBeVisible()
  expect(calls).toEqual([`/api/admin/series/${series.id}/games/1/file?preview=1 7001`, `/api/admin/series/${series.id}/games/1/file 7001`])
  expect(sent).toHaveLength(0) // the typed form sent nothing

  // A stranger in game 2: the problem names them and Confirm waits.
  await games.getByRole('button', { name: 'Jogo 2' }).click()
  await card.getByLabel('Escolher o arquivo do jogo 2').setInputFiles(file(7002))
  const second = card.getByRole('group', { name: 'Prévia de rakuzan-partida-7002.json' })
  await expect(second).toContainText('Stranger#BR1 não está nos elencos dos dois times.')
  await expect(second.getByRole('button', { name: 'Confirmar jogo 2' })).toBeDisabled()
  expect(await overflow(page)).toBe(0)
})
