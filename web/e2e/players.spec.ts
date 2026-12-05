import { type APIRequestContext, expect, type Page, type Route, test } from '@playwright/test'

// The players page and the player page (docs/players.md), on every project.
// The e2e server collects no Riot data, so every real card is empty: Pitbull
// gets a full card and one free agent joins the board through faked API
// responses. Data Dragon art is blocked; the cards fall back to their
// placeholders.

const RANK = { tier: 'MASTER', division: 'I', lp: 46, wins: 433, losses: 440 }
const STATS = { kda: 2.08, csPerMin: 6.3, winRate: 49.6 }
const VELKOZ = { id: 'Velkoz', name: "Vel'Koz" }
const AXES = { fighting: 25, damage: 63, survival: 25, farming: 75, vision: 38, earlyGame: 54, precision: 50, evasion: 75 }
const CHAMPIONS = [
  { ...VELKOZ, games: 44, winRate: 45.5, kda: 2.22 },
  { id: 'Shyvana', name: 'Shyvana', games: 35, winRate: 57.1, kda: 2.51 },
  { id: 'Vayne', name: 'Vayne', games: 22, winRate: 45.5, kda: 1.66 },
]
const NO_STATS = { kda: null, csPerMin: null, winRate: null }
const FREE_AGENT = {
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
}

// A page that moves on while its request is patched disposes the response:
// nothing is left to answer then.
const patch = (handler: (route: Route) => Promise<void>) => async (route: Route) => {
  try {
    await handler(route)
  } catch (err) {
    if (!String(err).includes('disposed')) throw err
  }
}

async function fakeCards(page: Page) {
  await page.route('https://ddragon.leagueoflegends.com/**', (route) => route.abort())
  await page.route('**/api/players', patch(async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    for (const p of body.players) {
      if (p.nickname === 'Pitbull')
        Object.assign(p, { status: 'ok', position: 'jungle', queue: 'solo', rank: RANK, stats: STATS, mainChampion: VELKOZ })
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
            axes: { ranked: Object.fromEntries(Object.keys(AXES).map((a) => [a, null])), league: null },
            axesGames: 0,
            axesPeers: 0,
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
    if (body.card?.player.nickname === 'Pitbull') {
      Object.assign(body.card, {
        status: 'ok',
        queue: 'solo',
        games: 559,
        rank: RANK,
        stats: STATS,
        mainChampion: VELKOZ,
        axes: { ranked: AXES, league: null },
        axesGames: 200,
        axesPeers: 4,
        topChampions: CHAMPIONS,
        highlights: [{ kind: 'pentakills', count: 3 }],
      })
      body.card.player.position = 'jungle'
      Object.assign(body, { ranks: { solo: RANK, flex: null }, champions: CHAMPIONS, firstGame: '2026-02-22T12:00:00Z' })
    }
    await route.fulfill({ response, json: body })
  }))
}

async function playerId(request: APIRequestContext, nickname: string): Promise<number> {
  const body = await (await request.get('/api/players')).json()
  return body.players.find((p: { nickname: string }) => p.nickname === nickname).id
}

function overflow(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

const heading = (page: Page, name: string) => page.getByRole('heading', { level: 1, name, exact: true })

test.beforeEach(async ({ page }) => {
  await fakeCards(page)
})

// A page may still be loading when a test ends: drop the patches in flight.
test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

test('lists every team with an anchor, and searches', async ({ page }) => {
  await page.goto('/jogadores')
  await expect(page.locator('.players-group')).toHaveCount(6)
  const gen = page.locator('#gen')
  await expect(gen.getByRole('heading', { level: 2 })).toHaveText('Geralmente é Noob')
  await expect(gen.getByRole('link')).toHaveCount(6)
  await expect(gen.getByRole('link', { name: /Pitbull/i })).toContainText('Mestre · 46 PDL')
  await expect(gen.getByRole('link', { name: /Koba/i })).toContainText('Nenhuma conta Riot vinculada')
  expect(await overflow(page)).toBe(0)

  await page.getByRole('navigation', { name: 'Ir para o time' }).getByRole('link', { name: 'Muxxi e Koitados' }).click()
  await expect(page).toHaveURL(/\/jogadores#mkoi$/)
  await expect(page.locator('#mkoi').getByRole('heading', { level: 2 })).toBeInViewport()

  const search = page.getByRole('searchbox', { name: 'Buscar jogador' })
  await search.fill('PITB')
  await expect(page.locator('.mini-card')).toHaveCount(1)
  await search.fill('joão bigode#garen') // Riot ID, any case
  await expect(page.locator('.mini-card')).toHaveText([/Bigode/i])
  await search.fill('nobody')
  await expect(page.getByText('Nenhum jogador encontrado para “nobody”.')).toBeVisible()
})

test('shows the free agents tab with the ways in', async ({ page }) => {
  await page.goto('/jogadores')
  const tab = page.getByRole('button', { name: /^Free agents/ })
  await tab.click()
  await expect(page).toHaveURL(/\?aba=free-agents$/)
  await expect(tab).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('link', { name: /Quero jogar/ })).toHaveAttribute('href', '/participar?via=free-agent#pedido')
  await expect(page.getByRole('link', { name: /Inscrever meu time/ })).toHaveAttribute('href', '/participar?via=time#pedido')
  await expect(page.locator('.mini-card')).toHaveCount(1)
  await expect(page.getByRole('link', { name: /Free Kick/ })).toContainText('Free agent')
  expect(await overflow(page)).toBe(0)

  await page.getByRole('searchbox', { name: 'Buscar jogador' }).fill('free#kick')
  await expect(page.locator('.mini-card')).toHaveCount(1)

  await page.goBack()
  await expect(page.getByRole('button', { name: /^Times/ })).toHaveAttribute('aria-pressed', 'true')
})

test('opens a player from the list and flips the card', async ({ page }) => {
  await page.goto('/jogadores')
  await page.locator('#gen').getByRole('link', { name: /Pitbull/i }).click()
  await expect(page).toHaveURL(/\/jogadores\/\d+-pitbull\?de=gen$/)
  await expect(heading(page, 'Pitbull')).toBeVisible()

  const card = page.getByRole('article', { name: 'Pitbull' })
  await expect(card).toContainText('Mestre · 46 PDL')
  await expect(card).toContainText('2,08')
  await expect(page.getByText('433V 440D · 49,6% de vitórias')).toBeVisible()
  expect(await overflow(page)).toBe(0)

  await card.getByRole('button', { name: 'Desempenho' }).click()
  await expect(card).toHaveAttribute('data-flipped', 'true')
  const flipBack = card.getByRole('button', { name: 'Voltar à carta' })
  await expect(flipBack).toBeFocused()
  await expect(card.getByRole('table')).toContainText('Farm75')
  // Each axis is a focus stop that says its values.
  await expect(card.getByRole('img', { name: 'Farm, Ranqueadas 75', exact: true })).toHaveAttribute('tabindex', '0')
  await expect(card.getByText('3 pentakills')).toBeVisible()
  expect(await overflow(page)).toBe(0)

  await flipBack.click()
  await expect(card).not.toHaveAttribute('data-flipped')
  await expect(card.getByRole('button', { name: 'Desempenho' })).toBeFocused()

  // Without clipboard permission the copy may fail; either way it says so.
  const copy = page.locator('.player-page__copy')
  await expect(copy).toHaveText('Copiar link')
  await copy.click()
  await expect(page.getByRole('status').filter({ hasText: /Link copiado|Não deu para copiar o link/ })).toHaveCount(1)
  await expect(copy).toHaveText(/Link copiado|Não deu para copiar o link/)
})

test('walks the team with previous / next and the arrow keys', async ({ page, request }) => {
  const id = await playerId(request, 'Bigode')
  await page.goto(`/jogadores/${id}-bigode?de=gen`)
  await expect(heading(page, 'Bigode')).toBeVisible()
  const pager = page.getByRole('navigation', { name: 'Jogadores de Geralmente é Noob' })
  await expect(pager).toContainText('1 de 6')
  await expect(pager.getByRole('button', { name: 'Anterior' })).toBeDisabled()

  await pager.getByRole('button', { name: 'Próximo: Dante' }).click()
  await expect(page).toHaveURL(/-dante\?de=gen$/)
  await expect(heading(page, 'Dante')).toBeVisible()
  await expect(pager).toContainText('2 de 6')

  await page.keyboard.press('ArrowRight')
  await expect(heading(page, 'Hugo')).toBeVisible()
  await page.keyboard.press('ArrowLeft')
  await expect(heading(page, 'Dante')).toBeVisible()
  await pager.getByRole('button', { name: 'Anterior: Bigode' }).click()
  await expect(heading(page, 'Bigode')).toBeVisible()

  // Behind a modal dialog (the account menu) the arrows stay with it: had
  // the first → moved to Hugo, ← would land on Dante, not Bigode.
  await page.keyboard.press('ArrowRight')
  await expect(heading(page, 'Dante')).toBeVisible()
  await page.evaluate(() => {
    const dialog = document.createElement('dialog')
    dialog.id = 'e2e-modal'
    dialog.append(document.createElement('button'))
    document.body.append(dialog)
    dialog.showModal()
  })
  await page.keyboard.press('ArrowRight')
  await page.evaluate(() => document.getElementById('e2e-modal')?.remove())
  await page.keyboard.press('ArrowLeft')
  await expect(heading(page, 'Bigode')).toBeVisible()
})

test('starts every player with the champion list folded', async ({ page, request }) => {
  const champions = Array.from({ length: 8 }, (_, i) => ({ id: `Champ${i}`, name: `Champ ${i}`, games: 20 - i, winRate: 50, kda: 2 }))
  await page.route('**/api/players/*', patch(async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    if (body.card) {
      Object.assign(body.card, { status: 'not_enough_data', queue: 'solo', games: 9, stats: STATS })
      Object.assign(body, { champions, firstGame: '2026-11-02T12:00:00Z' })
    }
    await route.fulfill({ response, json: body })
  }))
  const id = await playerId(request, 'Bigode')
  await page.goto(`/jogadores/${id}-bigode?de=gen`)
  // The threshold comes from the API, never a copy in the text.
  await expect(page.getByText(/Os atributos aparecem a partir de 15 partidas\./)).toBeVisible()
  await page.getByRole('button', { name: 'Mostrar todos (8)' }).click()
  await expect(page.getByRole('button', { name: 'Mostrar menos' })).toHaveAttribute('aria-expanded', 'true')

  await page.keyboard.press('ArrowRight')
  await expect(heading(page, 'Dante')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Mostrar todos (8)' })).toHaveAttribute('aria-expanded', 'false')
})

test('keeps a team with no approved player, and names substitutes', async ({ page }) => {
  await page.route('**/api/players', patch(async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    body.teams.push({ id: 9002, tag: 'NEW', name: 'Novatos', color: '#2e6afe', textColor: '#ffffff' })
    for (const p of body.players) if (p.nickname === 'Koba') p.substitute = true
    await route.fulfill({ response, json: body })
  }))
  await page.goto('/jogadores#new')
  const group = page.locator('#new')
  await expect(group).toContainText('Nenhum jogador aprovado neste time ainda.')
  await expect(group.getByRole('heading', { level: 2 })).toBeInViewport() // its anchor works
  await expect(page.getByRole('navigation', { name: 'Ir para o time' }).getByRole('link', { name: 'Novatos' })).toBeVisible()
  await expect(page.locator('#gen').getByRole('link', { name: /Koba/ })).toContainText('Reserva')
  expect(await overflow(page)).toBe(0)

  // A search keeps only the teams it found players in.
  await page.getByRole('searchbox', { name: 'Buscar jogador' }).fill('koba')
  await expect(page.locator('.players-group')).toHaveCount(1)
  await expect(page.locator('#new')).toHaveCount(0)
})

test('asks the list again on a later visit, and drops the pager for a player it lacks', async ({ page, request }) => {
  const id = await playerId(request, 'Koba')
  let claimed = false
  let listed = true
  await page.route('**/api/players', patch(async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    body.players = body.players.filter((p: { nickname: string }) => listed || p.nickname !== 'Koba')
    for (const p of body.players) if (p.nickname === 'Koba') p.linked = claimed
    await route.fulfill({ response, json: body })
  }))
  await page.goto(`/jogadores/${id}-koba`)
  const claim = page.getByRole('link', { name: 'Reivindicar este jogador' })
  await expect(claim).toBeVisible()

  // Claimed elsewhere; back on the page a minute later, the list says so.
  // Only Date.now moves: a fake clock also moves performance.now, which
  // stalls React's scheduler.
  claimed = true
  await claim.click()
  await expect(heading(page, 'Participar')).toBeVisible() // the player page is gone
  await page.evaluate(() => {
    const now = Date.now.bind(Date)
    Date.now = () => now() + 60_000
  })
  await page.goBack()
  await expect(heading(page, 'Koba')).toBeVisible()
  await expect(claim).toHaveCount(0)

  // A player the list does not have yet: the card, but no "0 of 5" pager.
  listed = false
  await page.goto(`/jogadores/${id}-koba`)
  await expect(heading(page, 'Koba')).toBeVisible()
  await expect(page.locator('.player-pager')).toHaveCount(0)
})

test('goes back to the players page from an unknown player', async ({ page }) => {
  await page.goto('/jogadores/99999-ninguem')
  await expect(page.getByRole('alert')).toHaveText('Jogador não encontrado.')
  await page.getByRole('button', { name: 'Jogadores', exact: true }).click()
  await expect(page).toHaveURL(/\/jogadores$/)
  await expect(page.getByRole('button', { name: /^Times/ })).toHaveAttribute('aria-pressed', 'true')
})

test('fixes a wrong slug and shows a player without a Riot account', async ({ page, request }) => {
  const id = await playerId(request, 'Koba')
  await page.goto(`/jogadores/${id}-someone-else`)
  await expect(page).toHaveURL(new RegExp(`/jogadores/${id}-koba$`))
  const card = page.getByRole('article', { name: 'Koba' })
  await expect(card).toContainText('Nenhuma conta Riot vinculada')
  await expect(card.getByRole('button', { name: 'Desempenho' })).toHaveCount(0)
  await expect(page.getByText(/Ainda sem Riot ID registrado/)).toBeVisible()
  await expect(page.getByRole('link', { name: 'Reivindicar este jogador' })).toHaveAttribute(
    'href',
    `/participar?via=sou-eu&jogador=${id}#pedido`,
  )

  await page.goto('/jogadores/not-a-player')
  await expect(page).toHaveURL(/\/jogadores$/)
  await expect(page.locator('.players-group')).toHaveCount(6)
})

test('goes back to the same tab and scroll position', async ({ page }) => {
  await page.goto('/jogadores?aba=free-agents')
  await page.getByRole('link', { name: /Free Kick/ }).click()
  await expect(page).toHaveURL(/\/jogadores\/9001-free-kick\?de=free-agents$/)
  await expect(heading(page, 'Free Kick')).toBeVisible()
  await page.getByRole('button', { name: 'Voltar para Free agents' }).click()
  await expect(page).toHaveURL(/\/jogadores\?aba=free-agents$/)
  await expect(page.getByRole('button', { name: /^Free agents/ })).toHaveAttribute('aria-pressed', 'true')

  await page.getByRole('button', { name: /^Times/ }).click()
  const last = page.locator('.players-group').last().locator('.mini-card').last()
  await last.scrollIntoViewIfNeeded()
  const before = await page.evaluate(() => window.scrollY)
  expect(before).toBeGreaterThan(0)
  await last.click()
  await expect(page).toHaveURL(/\/jogadores\/\d+-[a-z0-9-]+\?de=[a-z0-9]+$/) // the list's own h1 would pass for the page's
  await page.getByRole('button', { name: /^Voltar para/ }).click()
  await expect(page).toHaveURL(/\/jogadores$/)
  await expect.poll(async () => Math.abs((await page.evaluate(() => window.scrollY)) - before)).toBeLessThan(4)
})

test('links the home teaser to the players and their pages', async ({ page }) => {
  await page.goto('/')
  const teams = page.locator('#teams')
  await teams.getByRole('link', { name: 'Pitbull', exact: true }).click()
  await expect(page).toHaveURL(/\/jogadores\/\d+-pitbull$/)
  await expect(heading(page, 'Pitbull')).toBeVisible()
  await page.getByRole('button', { name: 'Voltar para Geralmente é Noob' }).click()
  await expect(page).toHaveURL(/\/jogadores#gen$/)
  await expect(page.locator('#gen').getByRole('heading', { level: 2 })).toBeInViewport()

  await page.goto('/#teams')
  await page.getByRole('link', { name: 'Ver jogadores e cartas' }).click()
  await expect(page).toHaveURL(/\/jogadores$/)
})
