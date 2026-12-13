import { type APIRequestContext, expect, type Locator, type Page, test } from '@playwright/test'
import { details, fakeCards, GAMES, patch, STATS, v2List, v2Profile } from './harness/cards.ts'

// The players page, the player page, card v2, "Mais detalhes" and the
// per-role views (docs/players.md), on every project. The e2e server
// collects no Riot data and has no championship game: cards, roles and
// details are faked (harness/cards.ts).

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

test('opens a player from the list and reads the radar on the card', async ({ page }) => {
  await page.goto('/jogadores')
  // The mini card carries the mini radar, named by its strongest axes.
  const mini = page.locator('#gen').getByRole('link', { name: /Pitbull/i })
  await expect(mini.getByRole('img', { name: /^Forte em / })).toBeVisible()
  await mini.click()
  await expect(page).toHaveURL(/\/jogadores\/\d+-pitbull\?de=gen$/)
  await expect(heading(page, 'Pitbull')).toBeVisible()
  // The card opens on the championship (2026-12-13); this test reads the ranked series.
  await page.getByRole('article', { name: 'Pitbull' }).getByRole('group', { name: 'Série' }).getByRole('button', { name: 'Ranqueadas' }).click()

  const card = page.getByRole('article', { name: 'Pitbull' })
  await expect(card).toContainText('Mestre · 46 PDL')
  await expect(card).toContainText('2,08')
  await expect(page.getByText('433V 440D · 49,6% de vitórias')).toBeVisible()
  expect(await overflow(page)).toBe(0)

  // One face: the radar is on the card, no flip, and nothing scrolls inside it.
  await expect(card.getByRole('table')).toContainText('Farm7469')
  // Each axis label is a button that says every series' value.
  await expect(
    card.getByRole('button', { name: 'Farm: Ranqueadas 74, 8,3 CS/min; Campeonato 69, 7,9 CS/min', exact: true }),
  ).toBeVisible()
  await expect(page.getByText('3 pentakills')).toBeVisible()
  expect(await card.evaluate((el) => [...el.querySelectorAll('*')].some((n) => n.scrollHeight > n.clientHeight + 1 && getComputedStyle(n).overflowY === 'auto'))).toBe(false)
  expect(await overflow(page)).toBe(0)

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

test('starts every player with the champion table folded', async ({ page, request }) => {
  const champions = Array.from({ length: 8 }, (_, i) => ({
    id: `Champ${i}`,
    name: `Champ ${i}`,
    games: 20 - i,
    wins: 10,
    kda: 2,
    csPerMin: 6,
    damagePerMin: 500,
    killParticipation: 50,
    laningLead: 40,
  }))
  await page.route('**/api/players/*', patch(async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    v2Profile(body)
    if (body.card) {
      Object.assign(body.card, { status: 'not_enough_data', queue: 'solo', games: 9, stats: STATS })
      Object.assign(body, { firstGame: '2026-11-02T12:00:00Z' })
    }
    await route.fulfill({ response, json: body })
  }))
  await page.route('**/api/players/*/champions?*', (route) =>
    route.fulfill({ json: { view: 'ranked', status: 'ok', queue: 'solo', position: null, games: 124, champions, minChampionGames: 10 } }),
  )
  const id = await playerId(request, 'Bigode')
  await page.goto(`/jogadores/${id}-bigode?de=gen`)
  // The threshold comes from the API, never a copy in the text.
  await expect(page.getByText(/Os atributos aparecem a partir de 15 partidas\./)).toBeVisible()
  await expect(page.locator('.champ-table tbody tr')).toHaveCount(6)
  await page.getByRole('button', { name: 'Mostrar todos (8)' }).click()
  await expect(page.getByRole('button', { name: 'Mostrar menos' })).toHaveAttribute('aria-expanded', 'true')
  await expect(page.locator('.champ-table tbody tr')).toHaveCount(8)

  await page.keyboard.press('ArrowRight')
  await expect(heading(page, 'Dante')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Mostrar todos (8)' })).toHaveAttribute('aria-expanded', 'false')
})

test('keeps a team with no approved player, and names substitutes', async ({ page }) => {
  await page.route('**/api/players', patch(async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    v2List(body)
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
    v2List(body)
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
  await expect(card.locator('.radar')).toHaveCount(0)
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

// The card's box: one fixed size whatever face shows.
async function size(locator: Locator) {
  const box = await locator.boundingBox()
  return { width: Math.round(box?.width ?? 0), height: Math.round(box?.height ?? 0) }
}

// Whether two boxes overlap.
async function overlaps(a: Locator, b: Locator) {
  const [p, q] = [await a.boundingBox(), await b.boundingBox()]
  if (!p || !q) return false
  return p.x < q.x + q.width && q.x < p.x + p.width && p.y < q.y + q.height && q.y < p.y + p.height
}

// What is wrong with the radar's nine labels on a card's back: two that
// overlap, one past the back's scroller or over the line under the chart,
// or a scroller that pans sideways. Empty when all is well.
// The radar's labels on the card: none covers another, leaves the card or
// reaches the foot (the stats and "Mais detalhes").
// A game list's game rows: the day rows head each day's games.
const gameRows = (table: Locator) => table.locator('tbody tr:not(.game-list__day)')

function radarFaults(card: Locator): Promise<string[]> {
  return card.evaluate((el) => {
    const faults: string[] = []
    const labels = [...el.querySelectorAll('.radar__label')].map((label) => ({ name: label.textContent, box: label.getBoundingClientRect() }))
    const frame = el.getBoundingClientRect()
    const foot = el.querySelector('.player-card__foot')?.getBoundingClientRect()
    labels.forEach(({ name, box }, i) => {
      for (const other of labels.slice(i + 1)) {
        const b = other.box
        if (box.left < b.right - 1 && b.left < box.right - 1 && box.top < b.bottom - 1 && b.top < box.bottom - 1) faults.push(`${name} covers ${other.name}`)
      }
      if (box.left < frame.left - 1 || box.right > frame.right + 1) faults.push(`${name} is past the card's edge`)
      if (foot && box.bottom > foot.top + 1) faults.push(`${name} reaches the foot`)
    })
    return faults
  })
}

test('shows card v2: the Nota Rakuzan, one size, both series on one scale', async ({ page, request }) => {
  const id = await playerId(request, 'Pitbull')
  await page.goto(`/jogadores/${id}-pitbull?de=gen`)
  const card = page.getByRole('article', { name: 'Pitbull' })
  const corner = card.locator('.overall')
  await expect(corner).toContainText('68')
  await expect(corner).toContainText('Nota Rakuzan')
  await expect(corner).toContainText('Provisória')
  // One fixed size: a tall card (--card-ratio), the same for every player.
  const front = await size(card)
  expect(front.height / front.width).toBeCloseTo(2, 1)

  // Championship first (2026-12-13): the card opens on it. Typed games have no
  // early game, precision or evasion, so those three leave the radar while no
  // championship game carries them — the ranked series beside it too.
  const views = card.getByRole('group', { name: 'Série' })
  await expect(views.getByRole('button', { name: 'Campeonato' })).toHaveAttribute('aria-pressed', 'true')
  await expect(card.locator('.radar__label')).toHaveCount(6)
  await expect(card.getByRole('button', { name: /^Precisão:/ })).toHaveCount(0)
  const farm = card.getByRole('button', { name: /^Farm:/ })
  await expect(farm).toContainText('69')
  await expect(farm).toContainText('7,9 CS/min')
  await page.mouse.move(0, 0) // no tilt
  await expect.poll(() => radarFaults(card)).toEqual([])
  // Which games and how, in the head's tip (a tap elsewhere closes it).
  const head = card.getByRole('button', { name: 'Desempenho' })
  await head.click()
  await expect(page.getByRole('tooltip')).toContainText('Média dos seus 4 jogos do campeonato como Jungle')
  // Nothing ranked below the card in the championship view (the user, 2026-12-06).
  await expect(page.getByText('Precisão em destaque · 81 (Ranqueadas)')).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Ranqueadas da temporada' })).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Recordes nas ranqueadas' })).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Jogaram juntos' })).toHaveCount(0)

  // The ranked series: the label shows its score and, on a standard axis, the real value.
  await views.getByRole('button', { name: 'Ranqueadas' }).click()
  await expect(card.locator('.radar__label')).toHaveCount(6)
  await expect(card.locator('.radar__series circle')).toHaveCount(6)
  await expect(farm).toContainText('74')
  await expect(farm).toContainText('8,3 CS/min')
  const gold = card.getByRole('button', { name: 'Ouro: Ranqueadas 71, 452 ouro/min; Campeonato 69, 448 ouro/min', exact: true })
  await expect(gold).toContainText('71')
  await expect(gold).toContainText('452 ouro/min')
  await expect(card.getByRole('button', { name: /^Luta:/ })).not.toContainText('/min') // league-referenced: the score only
  await head.click()
  await expect(page.getByRole('tooltip')).toContainText('Mediana dos seus 200 jogos ranqueados como Jungle')
  expect(await size(card)).toEqual(front)
  expect(await overflow(page)).toBe(0)

  // The design's floor: the labels and a long highlight still fit.
  await page.setViewportSize({ width: 320, height: 700 })
  await expect.poll(() => radarFaults(card)).toEqual([])
  await expect(page.getByText('65% de vitórias com Nunu e Willump em 20 partidas')).toBeVisible()
  await expect(page.getByText('Precisão em destaque · 81 (Ranqueadas)')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Recordes nas ranqueadas' })).toBeVisible()
  await views.getByRole('button', { name: 'Campeonato' }).click()
  await expect.poll(() => radarFaults(card)).toEqual([])
  expect(await overflow(page)).toBe(0)
})

test('shows farming for a support too, on the mid/top scale', async ({ page, request }) => {
  const id = await playerId(request, 'Jovi')
  await page.goto(`/jogadores/${id}-jovi?de=gen`)
  const card = page.getByRole('article', { name: 'Jovi' })
  await expect(card.locator('.radar__label')).toHaveCount(9)
  await expect(card.locator('.radar__series circle')).toHaveCount(9) // farming scores, low as it may be
  const farm = card.getByRole('button', { name: /^Farm: Ranqueadas \d+, [\d,]+ CS\/min/ })
  await expect(farm).toContainText('CS/min')
  await expect(farm).toHaveAccessibleDescription(/Suporte: na escala de mid\/top/)
  await expect(card.getByRole('button', { name: /^Ouro:/ })).toContainText('318 ouro/min')
  await expect(page.getByText('Visão em destaque · 82 (Ranqueadas)')).toBeVisible()
  await page.mouse.move(0, 0) // no tilt
  await expect.poll(() => radarFaults(card)).toEqual([])
  expect(await overflow(page)).toBe(0)
})

test('hides the series switch without championship games', async ({ page, request }) => {
  const id = await playerId(request, 'Bigode')
  await page.goto(`/jogadores/${id}-bigode?de=gen`)
  const card = page.getByRole('article', { name: 'Bigode' })
  await expect(card.locator('.overall__value')).toHaveText('–')
  await card.getByRole('button', { name: 'Desempenho' }).click()
  await expect(card.getByRole('button', { name: /^Farm:/ })).toContainText('74')
  await expect(card.getByRole('group', { name: 'Série' })).toHaveCount(0)
  await expect(card.getByText('Sem jogos do campeonato: só as ranqueadas.')).toBeVisible()
  await expect(page.locator('.overall-line')).toContainText('A Nota Rakuzan sai depois dos seus primeiros jogos do campeonato.')
  expect(await overflow(page)).toBe(0)
})

test('explains every number in a tip, by keyboard and by tap', async ({ page, request, isMobile }) => {
  const id = await playerId(request, 'Pitbull')
  await page.goto(`/jogadores/${id}-pitbull?de=gen`)
  const card = page.getByRole('article', { name: 'Pitbull' })
  const kda = card.getByRole('button', { name: 'O que é KDA?' })
  const tip = page.getByRole('tooltip')

  // Keyboard: focus opens it, Esc closes it.
  await page.keyboard.press('Tab')
  await kda.focus()
  await expect(tip).toBeVisible()
  await expect(tip).toContainText('(Abates + assistências) ÷ mortes')
  await expect(kda).toHaveAccessibleDescription(/Abates \+ assistências/)
  // It never covers the number it explains.
  expect(await overlaps(tip, card.locator('.player-card__stats dd').first())).toBe(false)
  await page.keyboard.press('Escape')
  await expect(tip).toHaveCount(0)

  // Tap (or click): it opens; a tap elsewhere closes it.
  const nota = card.getByRole('button', { name: 'O que é Nota Rakuzan?' })
  if (isMobile) await nota.tap()
  else await nota.click()
  await expect(tip).toContainText('Calculada só com jogos da Rakuzan League. Não é ranking da Riot nem MMR.')
  await expect(tip).toContainText('Provisória: 4 jogos como Jungle')
  const name = page.getByRole('heading', { level: 1 })
  if (isMobile) await name.tap()
  else await name.click()
  await expect(tip).toHaveCount(0)

  // A radar axis's label is its trigger.
  await card.getByRole('button', { name: 'Desempenho' }).click()
  const farm = card.getByRole('button', { name: /^Farm:/ })
  await expect(farm).toHaveAccessibleDescription(/na escala da sua posição/)
  if (isMobile) await farm.tap()
  else await farm.hover()
  await expect(tip).toContainText('Eixo padrão')
  await expect(tip).toContainText('Ranqueadas 74: 8,3 CS/min (74) · 200 jogos')
  expect(await overflow(page)).toBe(0)
})

test('opens Mais detalhes, folds its groups on phones, and Back closes it', async ({ page, request, isMobile }) => {
  const id = await playerId(request, 'Pitbull')
  await page.goto(`/jogadores/${id}-pitbull?de=gen&visao=ranqueadas`)
  await page.locator('.player-details').getByRole('button', { name: 'Mais detalhes' }).click()
  await expect(page).toHaveURL(/[?&]detalhes=ranqueadas/)
  const panel = page.getByRole('dialog', { name: 'Mais detalhes · Pitbull' })
  await expect(panel).toBeVisible()
  await expect(panel).toContainText('Mediana das suas 200 partidas Solo/Duo como Jungle')

  // Groups: the first open; the rest folded on phones, open on wide screens.
  await expect(panel.getByRole('button', { name: /^Combate/ })).toHaveAttribute('aria-expanded', 'true')
  const damage = panel.getByRole('button', { name: /^Dano/ })
  await expect(damage).toHaveAttribute('aria-expanded', isMobile ? 'false' : 'true')
  if (isMobile) await damage.click()
  await expect(panel.getByText('612/min', { exact: true })).toBeVisible()
  const kp = panel.locator('.stat').filter({ hasText: 'Participação em abates' })
  await expect(kp).toContainText('58,2%')
  await expect(kp).toContainText('típico 51%')
  await expect(panel.locator('.stat').filter({ hasText: 'Pentakills' })).toContainText('0,002/jogo')
  await expect(panel.getByRole('button', { name: 'O que é Participação em abates?' })).toHaveAccessibleDescription(
    /Entra no eixo Luta do radar/,
  )
  const vision = panel.getByRole('button', { name: /^Visão/ })
  await expect(vision).toContainText('2 números')
  if (isMobile) await vision.click()
  await expect(panel.locator('.stat').filter({ hasText: 'Sentinelas de controle/min' })).toContainText('0,06/min')

  // The map's text alternative: counts by zone; each kind toggles.
  const zones = panel.getByRole('table', { name: 'Por região do mapa' })
  await expect(zones.getByRole('row', { name: /Rota do topo/ })).toContainText('1')
  await expect(zones.getByRole('row', { name: /Rio/ })).toBeVisible()
  const deaths = panel.getByRole('button', { name: '2 mortes' })
  await deaths.click()
  await expect(deaths).toHaveAttribute('aria-pressed', 'false')
  await expect(panel.locator('.rift-map__death')).toHaveCount(0)
  // The minute range: up to minute 10 keeps two kills and no death.
  const range = panel.getByRole('group', { name: 'Minutos do jogo' })
  await expect(range).toContainText('Do minuto 0 ao 25: 6 marcas')
  await range.getByLabel('Até').fill('10')
  await expect(range).toContainText('Do minuto 0 ao 10: 2 marcas')
  await expect(panel.getByRole('button', { name: '2 abates' })).toBeVisible()
  await expect(panel.getByRole('button', { name: '0 mortes' })).toBeVisible()
  await expect(zones.getByRole('row', { name: /Rio/ })).toHaveCount(0)
  await range.getByLabel('Até').fill('25')
  await expect(range).toContainText('Do minuto 0 ao 25: 6 marcas')
  // The heat map: cells in place of the marks, one layer per kind shown.
  const heatSwitch = panel.getByRole('checkbox', { name: 'Mapa de calor' })
  await heatSwitch.check()
  await expect(panel.locator('.rift-map__kill')).toHaveCount(0)
  await expect(panel.locator('.rift-map__heat--kills rect')).toHaveCount(3)
  await expect(panel.locator('.rift-map__heat--deaths')).toHaveCount(0) // deaths are toggled off above
  await heatSwitch.uncheck()
  await expect(panel.locator('.rift-map__kill')).toHaveCount(3)

  // The latest games, grouped by day: three games on three days.
  const games = panel.getByRole('table', { name: 'Últimos jogos, do mais novo ao mais antigo' })
  await expect(gameRows(games)).toHaveCount(3)
  await expect(games.locator('.game-list__day')).toHaveCount(3)
  await expect(games.locator('.game-list__day').first()).toContainText('04/12/2026')
  await expect(games).toContainText('5/2/9')
  await expect(panel.getByRole('button', { name: /^Mostrar mais/ })).toHaveCount(0) // every game shows
  expect(await overflow(page)).toBe(0)
  expect(await panel.locator('.details-panel__body').evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)
  // At the design's floor the table still fits, its icons square.
  await page.setViewportSize({ width: 320, height: 700 })
  await expect.poll(() => panel.locator('.details-panel__body').evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)
  const icon = await games.locator('.champ-row__icon').first().boundingBox()
  expect(Math.round(icon?.width ?? 0)).toBe(Math.round(icon?.height ?? -1))

  // The championship view replaces the URL's view; Back closes the panel.
  await panel.getByRole('button', { name: 'Camp, 4 jogos do campeonato' }).click()
  await expect(page).toHaveURL(/[?&]detalhes=campeonato/)
  await expect(panel).toContainText('Média dos seus 4 jogos do campeonato como Jungle')
  await expect(panel.locator('.stat').filter({ hasText: 'Participação em abates' })).toContainText('liga 51%')
  await expect(panel).toContainText('contra Já Deu Gala · jogo 1')
  await page.goBack()
  await expect(panel).toBeHidden()
  await expect(page).not.toHaveURL(/detalhes=/)
  await expect(heading(page, 'Pitbull')).toBeVisible()
})

test('opens Mais detalhes from a link, and closes it in place', async ({ page, request }) => {
  const id = await playerId(request, 'Pitbull')
  await page.goto(`/jogadores/${id}-pitbull?de=gen&detalhes=campeonato`)
  const panel = page.getByRole('dialog', { name: 'Mais detalhes · Pitbull' })
  await expect(panel.getByRole('button', { name: 'Camp, 4 jogos do campeonato' })).toHaveAttribute('aria-pressed', 'true')
  await expect(panel).toContainText('Sem linha do tempo')
  await panel.getByRole('button', { name: 'Fechar' }).click()
  await expect(panel).toBeHidden()
  await expect(page).toHaveURL(/\?de=gen$/)
})

test('filters Mais detalhes by champion, in the URL', async ({ page, request }) => {
  // Each champion counts at the position it was played most at: ranked
  // offers those with 10+ games there, the championship view every champion
  // played; another one answers 400 (docs/players.md, Per-champion view).
  // The view's position is Jungle; Vel'Koz is measured at Mid.
  const offered = {
    ranked: [
      { id: 'Velkoz', name: "Vel'Koz", position: 'mid', games: 44 },
      { id: 'Heimerdinger', name: 'Heimerdinger', position: 'jungle', games: 12 },
    ],
    league: [
      { id: 'Velkoz', name: "Vel'Koz", position: 'jungle', games: 1 },
      { id: 'Shyvana', name: 'Shyvana', position: 'jungle', games: 1 },
    ],
  }
  const asked = (url: string) => {
    const q = new URL(url).searchParams
    const view = q.get('view') === 'league' ? 'league' : 'ranked'
    const id = q.get('champion')
    return { view, id, champion: offered[view].find((c) => c.id === id) } as const
  }
  await page.route('**/api/players/*/details?*', (route) => {
    const { view, id, champion } = asked(route.request().url())
    if (id && !champion) return route.fulfill({ status: 400, json: { error: 'too_few_champion_games' } })
    const all = details(view)
    return route.fulfill({
      json: {
        ...all,
        champion: champion ? { id: champion.id, name: champion.name } : null,
        position: champion ? champion.position : all.position,
        games: champion ? champion.games : all.games,
        champions: offered[view],
        minChampionGames: view === 'ranked' ? 10 : 1,
      },
    })
  })
  await page.route('**/api/players/*/games?*', (route) => {
    const { view, id, champion } = asked(route.request().url())
    if (id && !champion) return route.fulfill({ status: 400, json: { error: 'too_few_champion_games' } })
    return route.fulfill({ json: { view, games: GAMES[view].filter((g) => !id || g.champion.id === id) } })
  })

  const id = await playerId(request, 'Pitbull')
  await page.goto(`/jogadores/${id}-pitbull?de=gen&visao=ranqueadas`)
  await page.locator('.player-details').getByRole('button', { name: 'Mais detalhes' }).click()
  const panel = page.getByRole('dialog', { name: 'Mais detalhes · Pitbull' })
  const filter = panel.getByRole('group', { name: 'Campeão' })
  const summary = panel.locator('.details-panel__summary')
  await expect(filter.getByRole('button', { name: 'Todos, 200 jogos' })).toHaveAttribute('aria-pressed', 'true')
  await expect(filter.getByRole('button')).toHaveCount(3)
  await expect(panel.getByRole('button', { name: 'O que é Campeão?' })).toHaveAccessibleDescription(
    /campeões com 10 ou mais partidas Solo\/Duo numa mesma posição/,
  )
  // A champion measured at another position than the view's says which.
  const velkoz = filter.getByRole('button', { name: "Vel'Koz, 44 jogos como Mid" })
  await expect(velkoz).toContainText('Mid · 44')
  await expect(filter.getByRole('button', { name: 'Heimerdinger, 12 jogos' })).not.toContainText('Jungle')

  // One champion: the numbers at its position, the summary and the latest games.
  await velkoz.click()
  await expect(page).toHaveURL(/[?&]detalhes=ranqueadas&campeao=Velkoz/)
  await expect(summary).toContainText("Mediana das suas 44 partidas Solo/Duo como Mid com Vel'Koz")
  await expect(panel.getByRole('heading', { name: "Últimas partidas ranqueadas como Mid com Vel'Koz" })).toBeVisible()
  const games = panel.getByRole('table', { name: 'Últimos jogos, do mais novo ao mais antigo' })
  await expect(gameRows(games)).toHaveCount(1)
  await expect(games).toContainText("Vel'Koz")

  // The other view keeps a champion it offers, any count; drops one it does not.
  await panel.getByRole('button', { name: /^Camp,/ }).click()
  await expect(page).toHaveURL(/[?&]detalhes=campeonato&campeao=Velkoz/)
  await expect(summary).toContainText("Média do seu 1 jogo do campeonato como Jungle com Vel'Koz")
  await filter.getByRole('button', { name: 'Shyvana, 1 jogo' }).click()
  await expect(summary).toContainText('Média do seu 1 jogo do campeonato como Jungle com Shyvana')
  await panel.getByRole('button', { name: /^Ranqueadas,/ }).click()
  await expect(filter.getByRole('button', { name: 'Todos, 200 jogos' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page).not.toHaveURL(/campeao=/)
  await expect(summary).toContainText('Mediana das suas 200 partidas Solo/Duo como Jungle,')

  await filter.getByRole('button', { name: 'Heimerdinger, 12 jogos' }).click()
  await expect(summary).toContainText('com Heimerdinger')
  expect(await overflow(page)).toBe(0)
  expect(await panel.locator('.details-panel__body').evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)

  // Back closes the panel and its filter; a link opens both.
  await page.goBack()
  await expect(panel).toBeHidden()
  await expect(page).toHaveURL(/\?de=gen&visao=ranqueadas$/)
  await page.goto(`/jogadores/${id}-pitbull?de=gen&detalhes=campeonato&campeao=Velkoz`)
  await expect(filter.getByRole('button', { name: "Vel'Koz, 1 jogo" })).toHaveAttribute('aria-pressed', 'true')
  await expect(summary).toContainText("com Vel'Koz")
})

test('turns a card with no Riot account to its championship series', async ({ page, request }) => {
  await page.unrouteAll()
  await fakeCards(page, { kobaLeague: true })
  const id = await playerId(request, 'Koba')
  await page.goto(`/jogadores/${id}-koba`)
  const card = page.getByRole('article', { name: 'Koba' })
  await expect(card).toContainText('Nenhuma conta Riot vinculada')
  await expect(card.locator('.overall__value')).toHaveText('61')
  await card.getByRole('button', { name: 'Desempenho' }).click()
  await expect(card.locator('.legend')).toContainText('Campeonato')
  await expect(card.locator('.legend')).not.toContainText('Ranqueadas')
  await expect(card.getByRole('group', { name: 'Série' })).toHaveCount(0)
  await expect(card.getByRole('button', { name: /^Luta:/ })).toContainText('70')
  await expect(page.getByRole('tooltip')).toContainText('Média dos seus 7 jogos do campeonato como Mid')
  expect(await overflow(page)).toBe(0)
})

test('gives every mini card one size, the Nota in its corner', async ({ page }) => {
  await page.goto('/jogadores')
  const group = page.locator('#gen')
  const cards = group.locator('.mini-card')
  await expect(cards).toHaveCount(6)
  await expect(group.getByRole('link', { name: /^Pitbull Forte em .* Nota Rakuzan 68/ })).toBeVisible()
  await expect(group.getByRole('link', { name: /^Bigode Forte em .* Nota Rakuzan ainda sem valor/ })).toContainText('–')
  const sizes = await cards.evaluateAll((els) =>
    els.map((el) => `${Math.round(el.getBoundingClientRect().width)}x${Math.round(el.getBoundingClientRect().height)}`),
  )
  expect(new Set(sizes).size).toBe(1)
})

// --- Per-role views (docs/players.md, Per-role views) ---

test('groups the Funções tab by role, sorts by name or Nota, and searches', async ({ page }) => {
  await page.unrouteAll()
  await fakeCards(page, { kobaLeague: true })
  await page.goto('/jogadores')
  await page.getByRole('button', { name: /^Funções/ }).click()
  await expect(page).toHaveURL(/\?aba=funcoes$/)
  await expect(page.getByRole('button', { name: /^Funções/ })).toHaveAttribute('aria-pressed', 'true')

  // Fixed order, top to support, then the players with no role yet; a role
  // with no player keeps its group.
  await expect(page.locator('.players-group')).toHaveCount(6)
  await expect(page.locator('.players-group h2')).toHaveText(['Top', 'Jungle', 'Mid', 'Bot', 'Suporte', 'Sem função ainda'])
  await expect(page.locator('#top')).toContainText('Ninguém nesta função ainda.')

  // A role measured in championship games: its share and a second role,
  // then the same numbers as the Times tab (KDA, CS/min, win rate); the
  // card opens the player on that role and view.
  const pitbull = page.locator('#jungle').getByRole('link', { name: /Pitbull/ })
  await expect(pitbull).toContainText('Jungle · 80% do camp')
  await expect(pitbull).toContainText('também: Mid 20%')
  await expect(pitbull).toContainText('KDA2,08')
  await expect(pitbull).toContainText('CS/min6,3')
  await expect(pitbull).toHaveAttribute('href', /\?de=funcoes-jungle&funcao=jungle&visao=campeonato$/)
  const bigode = page.locator('#mid').getByRole('link', { name: /Bigode/ })
  await expect(bigode).toContainText('Mid · pelo elenco')
  await expect(bigode).toContainText('KDA2,08')
  await expect(bigode).toHaveAttribute('href', /\?de=funcoes-mid&funcao=mid$/)

  // Nome by default; Nota Rakuzan puts the rated first, the rest by name.
  const mid = page.locator('#mid .mini-card__name')
  await expect(mid).toHaveText(['Bigode', 'Koba'])
  const sort = page.getByRole('group', { name: 'Ordenar por' })
  await expect(sort.getByRole('button', { name: 'Nome' })).toHaveAttribute('aria-pressed', 'true')
  await sort.getByRole('button', { name: 'Nota Rakuzan' }).click()
  await expect(page).toHaveURL(/[?&]ordem=nota/)
  await expect(mid).toHaveText(['Koba', 'Bigode'])
  expect(await overflow(page)).toBe(0)

  // The search keeps only the groups it found players in; a role link jumps.
  await page.getByRole('searchbox', { name: 'Buscar jogador' }).fill('kob')
  await expect(page.locator('.players-group')).toHaveCount(1)
  await expect(page.locator('#mid .mini-card')).toHaveCount(1)
  await page.getByRole('searchbox', { name: 'Buscar jogador' }).fill('')
  await page.getByRole('navigation', { name: 'Ir para a função' }).getByRole('link', { name: 'Suporte' }).click()
  await expect(page).toHaveURL(/#support$/)
  await expect(page.locator('#support h2')).toBeInViewport()

  // The design's floor: five tabs in two rows (three, then two), every tab
  // whole, and nothing pushes the page sideways.
  const tabTops = () =>
    page
      .getByRole('group', { name: 'Mostrar' })
      .getByRole('button')
      .evaluateAll((els) => new Set(els.map((el) => Math.round(el.getBoundingClientRect().top))).size)
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await tabTops()).toBe(2)
  await page.setViewportSize({ width: 320, height: 700 })
  expect(await tabTops()).toBe(2)
  expect(await overflow(page)).toBe(0)
})

test('opens a player on the role from the Funções tab, walks the role, and Back returns there', async ({ page }) => {
  // Bigode's Mid is by the roster (ranked), Koba's measured in championship games.
  await page.unrouteAll()
  await fakeCards(page, { kobaLeague: true })
  await page.goto('/jogadores?aba=funcoes')
  await page.locator('#mid').getByRole('link', { name: /Bigode/ }).click()
  await expect(page).toHaveURL(/\/jogadores\/\d+-bigode\?de=funcoes-mid&funcao=mid$/)
  await expect(heading(page, 'Bigode')).toBeVisible()
  const strip = page.getByRole('group', { name: 'Função' })
  await expect(strip.getByRole('button', { name: /^Mid:/ })).toHaveAttribute('aria-pressed', 'true')

  // Previous / next walk the role group, on that role, each neighbor in the
  // view its own card opens: one player's view never follows to the next.
  const pager = page.getByRole('navigation', { name: 'Jogadores de Mid' })
  await expect(pager).toContainText('1 de 2')
  await pager.getByRole('button', { name: 'Próximo: Koba' }).click()
  await expect(page).toHaveURL(/-koba\?de=funcoes-mid&funcao=mid&visao=campeonato$/)
  await expect(heading(page, 'Koba')).toBeVisible()
  await pager.getByRole('button', { name: 'Anterior: Bigode' }).click()
  await expect(page).toHaveURL(/-bigode\?de=funcoes-mid&funcao=mid$/)
  await expect(heading(page, 'Bigode')).toBeVisible()

  // A view the visitor picks on the page stays with the walk.
  await page.locator('.player-role').getByRole('button', { name: /^Camp,/ }).click()
  await expect(page).toHaveURL(/-bigode\?de=funcoes-mid&funcao=mid&visao=campeonato$/)
  await pager.getByRole('button', { name: 'Próximo: Koba' }).click()
  await expect(page).toHaveURL(/-koba\?de=funcoes-mid&funcao=mid&visao=campeonato$/)
  await expect(heading(page, 'Koba')).toBeVisible()

  await page.getByRole('button', { name: 'Voltar para Mid' }).click()
  await expect(page).toHaveURL(/\/jogadores\?aba=funcoes$/)
  await expect(page.getByRole('button', { name: /^Funções/ })).toHaveAttribute('aria-pressed', 'true')

  // Sorted by the Nota, the walk follows that order, and Back keeps it.
  await page.getByRole('group', { name: 'Ordenar por' }).getByRole('button', { name: 'Nota Rakuzan' }).click()
  const koba = page.locator('#mid').getByRole('link', { name: /Koba/ })
  await expect(koba).toHaveAttribute('href', /\?de=funcoes-mid-nota&funcao=mid&visao=campeonato$/)
  await koba.click()
  await expect(heading(page, 'Koba')).toBeVisible()
  await expect(pager).toContainText('1 de 2')
  await pager.getByRole('button', { name: 'Próximo: Bigode' }).click()
  await expect(page).toHaveURL(/-bigode\?de=funcoes-mid-nota&funcao=mid$/)
  await expect(heading(page, 'Bigode')).toBeVisible()
  await page.getByRole('button', { name: 'Voltar para Mid' }).click()
  await expect(page).toHaveURL(/\/jogadores\?aba=funcoes&ordem=nota$/)
})

test('rescores the page by role, in the URL, and dims a role under the minimum', async ({ page, isMobile }) => {
  await page.goto('/jogadores')
  await page.locator('#gen').getByRole('link', { name: /Pitbull/ }).click()
  await expect(heading(page, 'Pitbull')).toBeVisible()
  // The card opens on the championship (2026-12-13); the ranked view's numbers first.
  await page.getByRole('article', { name: 'Pitbull' }).getByRole('group', { name: 'Série' }).getByRole('button', { name: 'Ranqueadas' }).click()
  const strip = page.getByRole('group', { name: 'Função' })
  const role = page.locator('.player-role')

  // The main role first, its numbers in the ranked view.
  const jungle = strip.getByRole('button', { name: 'Jungle: 200 partidas · 110V-90D · 55%' })
  await expect(jungle).toHaveAttribute('aria-pressed', 'true')
  await expect(role.getByRole('button', { name: 'Ranqueadas, 200 partidas' })).toHaveAttribute('aria-pressed', 'true')
  const tiles = page.locator('.headline-tiles')
  await expect(page.getByRole('heading', { name: 'Jungle nas ranqueadas', exact: true })).toBeVisible()
  await expect(tiles.locator('.headline-tile').first()).toContainText('Participação em abates')
  await expect(tiles.locator('.headline-tile').first()).toContainText('58,2%')
  await expect(tiles.locator('.headline-tile').first()).toContainText('típico 51% · 200 jogos')

  // Recent form: neutral arrows, the difference in words.
  const form = page.locator('.form-block').filter({ hasText: 'Vitórias' })
  await expect(form).toContainText('55%')
  await expect(form).toContainText('temporada 50,2%')
  await expect(form).toContainText('↑+4,8 p.p. vs temporada')
  await expect(page.locator('.form-block').filter({ hasText: 'KDA' })).toContainText('→igual à temporada')

  // By game length: four bands with games, win rate and the role's first tile.
  const lengths = page.getByRole('table', { name: 'Por duração da partida' })
  await expect(lengths.getByRole('row')).toHaveCount(5)
  await expect(lengths.getByRole('row', { name: /^até 25 min/ })).toContainText('38')
  await expect(lengths.getByRole('row', { name: /^até 25 min/ })).toContainText('63,2%')
  await expect(lengths.getByRole('row', { name: /^35\+ min/ })).toContainText('55,1%')
  await expect(page.getByText('200 partidas ranqueadas como Jungle, por duração')).toBeVisible()

  // A role under the ranked minimum is dimmed (aria-disabled, which
  // Playwright waits on): a tap explains, never selects.
  const top = strip.getByRole('button', { name: /^Top:/ })
  await expect(top).toHaveAttribute('aria-disabled', 'true')
  if (isMobile) await top.tap({ force: true })
  else await top.click({ force: true })
  await expect(page.getByRole('tooltip')).toContainText('9 partidas ranqueadas aqui: uma função ranqueada aparece a partir de 15 partidas.')
  await expect(page).not.toHaveURL(/funcao=/)

  // Mid: the card, tiles and table follow, the URL keeps it.
  const card = page.getByRole('article', { name: 'Pitbull' })
  await card.getByRole('button', { name: 'Desempenho' }).click()
  const farm = card.getByRole('button', { name: /^Farm:/ })
  await expect(farm).toContainText('74')
  // While Mid loads, the last role's tiles stay, dimmed: nothing below jumps.
  let release = () => {}
  const loading = new Promise<void>((resolve) => {
    release = resolve
  })
  await page.route('**/api/players/*?position=mid', async (route) => {
    await loading
    await route.fallback()
  })
  await strip.getByRole('button', { name: /^Mid:/ }).click()
  await expect(page).toHaveURL(/[?&]funcao=mid/)
  const tilesBlock = page.locator('section[aria-labelledby="details-tiles"]')
  await expect(tilesBlock).toHaveAttribute('aria-busy', 'true')
  await expect(tiles.locator('.headline-tile')).toHaveCount(4)
  release()
  await expect(tilesBlock).not.toHaveAttribute('aria-busy')
  await expect(strip.getByRole('button', { name: /^Mid:/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(farm).toContainText('88')
  await expect(farm).toContainText('8,9 CS/min')
  await expect(page.getByRole('heading', { name: 'Mid nas ranqueadas', exact: true })).toBeVisible()
  await expect(tiles.locator('.headline-tile').first()).toContainText('Dano/min')
  await expect(card.locator('.overall__value')).toHaveText('–')
  await expect(page.getByRole('heading', { name: 'Campeões como Mid nas ranqueadas' })).toBeVisible()

  // The championship view at that role: typed stats, a small sample marked.
  await role.getByRole('button', { name: 'Camp, 1 jogo do campeonato' }).click()
  await expect(page).not.toHaveURL(/visao=/) // the championship is the page's default view (2026-12-13)
  await expect(page.getByRole('heading', { name: 'Mid no campeonato', exact: true })).toBeVisible()
  const glyph = tiles.getByRole('button', { name: 'Amostra pequena' })
  await expect(glyph).toHaveAccessibleDescription('Amostra pequena (1 jogo): este número ainda pode mudar bastante.')
  await expect(page.locator('.form-blocks')).toHaveCount(0) // ranked only
  await expect(page.locator('.length-table')).toHaveCount(0)
  expect(await overflow(page)).toBe(0)
  await page.setViewportSize({ width: 320, height: 700 })
  expect(await overflow(page)).toBe(0)

  // A link opens on the role; choosing one replaces the URL, so Back leaves.
  await page.goBack()
  await expect(page).toHaveURL(/\/jogadores$/)
})

test('shows the radar axis references and every role row at 390px', async ({ page, request, isMobile }) => {
  const id = await playerId(request, 'Pitbull')
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(`/jogadores/${id}-pitbull?de=gen&visao=ranqueadas`)
  // Below md, five segments side by side and the chosen role's line under them.
  const rows = page.getByRole('group', { name: 'Função' }).getByRole('button')
  await expect(rows).toHaveCount(6) // the five lanes, then Geral on its own line
  const boxes = await rows.evaluateAll((els) => els.map((el) => el.getBoundingClientRect().top))
  expect(new Set(boxes.slice(0, 5).map(Math.round)).size).toBe(1)
  expect(boxes[5]).toBeGreaterThan(boxes[0])
  await expect(page.locator('.role-strip__selected')).toHaveText('Jungle · 200 partidas · 110V-90D · 55%')
  expect(await overflow(page)).toBe(0)

  // Geral: every lane together, in the URL; the radar's line says so and
  // the champion table reads every lane.
  await rows.filter({ hasText: 'Geral' }).click()
  await expect(page).toHaveURL(/funcao=geral/)
  await expect(page.locator('.role-strip__selected')).toContainText('Geral · ')
  await expect(page.getByRole('heading', { name: 'Campeões em todas as funções nas ranqueadas' })).toBeVisible()
  expect(await overflow(page)).toBe(0)
  await rows.filter({ hasText: 'Jungle' }).click()
  await expect(page).toHaveURL(/funcao=jungle/)

  // A radar axis's tip: floor, typical and excellence from the benchmarks.
  const card = page.getByRole('article', { name: 'Pitbull' })
  await card.getByRole('button', { name: 'Desempenho' }).click()
  const farm = card.getByRole('button', { name: /^Farm:/ })
  if (isMobile) await farm.tap()
  else await farm.click()
  const tip = page.getByRole('tooltip')
  await expect(tip).toContainText('piso 5,1 · típico 6,1 · excelência 8,2')
  await expect(tip.locator('.ref-bar__tick')).toHaveCount(3)
})

test('sorts the champion table and opens a champion in Mais detalhes', async ({ page, request }) => {
  const id = await playerId(request, 'Pitbull')
  await page.goto(`/jogadores/${id}-pitbull?de=gen&visao=ranqueadas`)
  const table = page.getByRole('table', { name: /Campeões como Jungle nas ranqueadas/ })
  const names = table.locator('tbody .champ-table__name')
  await expect(names).toHaveText(['Shyvana', 'Nunu e Willump', 'Heimerdinger', 'Kindred'])

  // By win rate, high to low; again, low to high.
  const wr = table.getByRole('columnheader', { name: 'V%' })
  await wr.getByRole('button').click()
  await expect(wr).toHaveAttribute('aria-sort', 'descending')
  await expect(names).toHaveText(['Kindred', 'Nunu e Willump', 'Shyvana', 'Heimerdinger'])
  await wr.getByRole('button').click()
  await expect(wr).toHaveAttribute('aria-sort', 'ascending')
  await expect(names.first()).toHaveText('Heimerdinger')
  await expect(table.getByRole('columnheader', { name: 'Jogos' })).not.toHaveAttribute('aria-sort')

  // 10+ ranked games set the details filter; fewer are plain text.
  await expect(table.getByRole('link')).toHaveCount(3)
  await expect(table.getByRole('row', { name: /Kindred/ }).getByRole('link')).toHaveCount(0)
  await table.getByRole('link', { name: 'Abrir Mais detalhes com Shyvana' }).click()
  await expect(page).toHaveURL(/[?&]detalhes=ranqueadas&campeao=Shyvana/)
  const panel = page.getByRole('dialog', { name: 'Mais detalhes · Pitbull' })
  await expect(panel).toBeVisible()
  await page.goBack()
  await expect(panel).toBeHidden()
  await expect(page).toHaveURL(/\?de=gen&visao=ranqueadas$/)

  // The table scrolls inside itself; the page never does.
  await page.setViewportSize({ width: 320, height: 700 })
  expect(await overflow(page)).toBe(0)
})

test('always shows the Mais detalhes view switch, Camp too with no championship game', async ({ page, request }) => {
  await page.route('**/api/players/*/details?*', (route) => {
    const league = new URL(route.request().url()).searchParams.get('view') === 'league'
    return route.fulfill({ json: league ? { ...details('league'), status: 'no_games', games: 0, groups: [], timeline: null } : details('ranked') })
  })
  await page.route('**/api/players/*/games?*', (route) => route.fulfill({ json: { view: 'league', games: [] } }))
  const id = await playerId(request, 'Bigode')
  await page.goto(`/jogadores/${id}-bigode?de=gen`)
  await page.locator('.player-details').getByRole('button', { name: 'Mais detalhes' }).click()
  const panel = page.getByRole('dialog', { name: 'Mais detalhes · Bigode' })
  const views = panel.getByRole('group', { name: 'Série' })
  await expect(views.getByRole('button')).toHaveCount(2)
  await expect(views.getByRole('button', { name: 'Ranqueadas, 120 partidas' })).toHaveAttribute('aria-pressed', 'true')
  const camp = views.getByRole('button', { name: 'Camp, 0 jogos do campeonato' })
  await expect(camp).toBeVisible()
  await camp.click()
  await expect(page).toHaveURL(/[?&]detalhes=campeonato/)
  await expect(camp).toHaveAttribute('aria-pressed', 'true')
  await expect(panel.locator('.details-panel__summary')).toContainText('Nenhum jogo do campeonato ainda.')
  expect(await overflow(page)).toBe(0)
})

test('answers a view with no game at all with its own empty state, whatever the role', async ({ page, request }) => {
  // The API answers an empty view's status at any position (docs/players.md → API).
  await page.route('**/api/players/*/details?*', (route) => {
    const view = new URL(route.request().url()).searchParams.get('view') === 'league' ? 'league' : 'ranked'
    const empty = { ...details(view), groups: [], games: 0, timeline: null }
    return route.fulfill({ json: view === 'league' ? { ...empty, status: 'no_games' } : { ...empty, status: 'no_riot_account', queue: null } })
  })
  await page.route('**/api/players/*/games?*', (route) => route.fulfill({ json: { view: 'league', games: [] } }))

  // Bigode has no championship game: Camp at Mid opens Camp's empty state,
  // not a line about the role.
  const bigode = await playerId(request, 'Bigode')
  await page.goto(`/jogadores/${bigode}-bigode?funcao=mid&visao=campeonato&detalhes=campeonato`)
  const panel = page.getByRole('dialog', { name: 'Mais detalhes · Bigode' })
  await expect(panel.getByRole('button', { name: 'Camp, 0 jogos do campeonato' })).toHaveAttribute('aria-pressed', 'true')
  await expect(panel.locator('.details-panel__summary')).toContainText('Cada jogo da temporada entra aqui quando o placar é registrado')
  await expect(panel).not.toContainText('como Mid ainda')
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()
  await expect(page.locator('.player-role__note')).toHaveCount(0)

  // Koba has no Riot account: no role would give him ranked numbers.
  const koba = await playerId(request, 'Koba')
  await page.goto(`/jogadores/${koba}-koba?funcao=mid&detalhes=ranqueadas`)
  const kobaPanel = page.getByRole('dialog', { name: 'Mais detalhes · Koba' })
  await expect(kobaPanel.locator('.details-panel__summary')).toHaveText('Sem conta Riot vinculada: não há partidas ranqueadas para mostrar.')
  await expect(kobaPanel).not.toContainText('escolha outra função')
  await page.keyboard.press('Escape')
  await expect(kobaPanel).toBeHidden()
  await expect(page.locator('.player-role__note')).toHaveCount(0)
})

test('shows one error, with its retry, when the profile fails', async ({ page, request }) => {
  const id = await playerId(request, 'Bigode')
  await page.route(`**/api/players/${id}`, (route) => route.fulfill({ status: 500, json: { error: 'internal' } }))
  await page.goto(`/jogadores/${id}-bigode?de=gen`)
  await expect(heading(page, 'Bigode')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Tentar de novo' })).toHaveCount(1)
})

// Records (docs/players.md, Stats views — item 2): the league's on the
// Recordes tab, the player's on their page.
const RECORD_GAME = { matchId: 'BR1_1', queue: 'solo', playedAt: '2026-03-12T21:40:00Z', duration: 1964, position: 'jungle', champion: { id: 'Jinx', name: 'Jinx' }, win: true }

test('lists the championship records with links to players and games', async ({ page, request }) => {
  const list = await (await request.get('/api/players')).json()
  const pitbull = list.players.find((p: { nickname: string }) => p.nickname === 'Pitbull')
  const team = { id: 1, tag: 'GEN', name: 'Geralmente é Noob', color: '#c8aa6e', textColor: '#1c1c1c' }
  const opponent = { id: 2, tag: 'JDG', name: 'Já Deu Gala', color: '#f0a0c0', textColor: '#1c1c1c' }
  const record = (key: string, value: number) => ({
    key, value, player: { id: pitbull.id, slug: pitbull.slug, nickname: 'Pitbull' }, team, champion: { id: 'Jinx', name: 'Jinx' }, position: 'bot',
    series: { id: 1, game: 2, opponent }, playedAt: '2026-12-12T21:40:00Z', duration: 1964,
  })
  await page.route('**/api/records', (route) => route.fulfill({ json: { records: [record('kills', 12), record('csPerMin', 9.46)] } }))
  await page.goto('/jogadores?aba=recordes')
  await expect(page.getByRole('button', { name: 'Recordes' })).toHaveAttribute('aria-pressed', 'true')
  const table = page.getByRole('table', { name: 'Recordes do campeonato' })
  const kills = table.getByRole('row', { name: /Mais abates/ })
  await expect(kills).toContainText('12')
  await expect(kills.getByRole('link', { name: 'Pitbull' })).toHaveAttribute('href', `/jogadores/${pitbull.id}-${pitbull.slug}`)
  await expect(kills.getByRole('link', { name: 'vs JDG · jogo 2' })).toHaveAttribute('href', '/jogos/1?jogo=2')
  await expect(table.getByRole('row', { name: /Melhor CS\/min/ })).toContainText('9,5')
  expect(await overflow(page)).toBe(0)
  await page.setViewportSize({ width: 320, height: 700 })
  expect(await overflow(page)).toBe(0)

  // No game yet: one line.
  await page.route('**/api/records', (route) => route.fulfill({ json: { records: [] } }))
  await page.reload()
  await expect(page.getByText('Nenhum jogo do campeonato registrado ainda.')).toBeVisible()
})

test('shows the championship by role and the champion meta, in a neutral order', async ({ page }) => {
  const role = (position: string, lines: number) => ({
    position, lines, players: lines, kills: 4.5, deaths: 3, assists: 7.2, csPerMin: 7.1, damagePerMin: 612, goldPerMin: 398,
    visionPerMin: 1.12, killParticipation: lines > 0 ? 0.55 : null,
  })
  const champion = (id: string, name: string, games: number, wins: number) => ({
    champion: { id, name }, games, wins, players: 2, positions: [{ position: 'mid', games }],
  })
  // Zed and Ahri tie on games: by name between them; Aatrox has the most.
  const stats = {
    games: 4,
    byRole: [role('top', 8), role('jungle', 8), role('mid', 8), role('bot', 8), role('support', 0)],
    champions: [champion('Aatrox', 'Aatrox', 4, 3), champion('Ahri', 'Ahri', 2, 2), champion('Zed', 'Zed', 2, 0)],
  }
  await page.route('**/api/championship/stats', (route) => route.fulfill({ json: stats }))
  await page.goto('/jogadores?aba=campeonato')
  await expect(page.getByRole('button', { name: 'Campeonato' })).toHaveAttribute('aria-pressed', 'true')
  const roles = page.getByRole('table', { name: 'Campeonato por função' })
  await expect(roles.getByRole('row')).toHaveCount(6) // the head and the five lanes
  await expect(roles.getByRole('row', { name: /^Jungle/ })).toContainText('4,5 / 3,0 / 7,2')
  await expect(roles.getByRole('row', { name: /^Suporte/ })).toContainText('—') // no line yet
  const meta = page.getByRole('table', { name: 'Meta de campeões' })
  const rows = meta.locator('tbody tr')
  await expect(rows.locator('.champ-table__name')).toHaveText(['Aatrox', 'Ahri', 'Zed'])
  await expect(rows.nth(1)).toContainText('2V-0D') // Ahri: wins shown, never ranked by them
  await page.getByRole('button', { name: 'Por nome' }).click()
  await expect(rows.locator('.champ-table__name')).toHaveText(['Aatrox', 'Ahri', 'Zed'])
  expect(await overflow(page)).toBe(0)
  await page.setViewportSize({ width: 320, height: 700 })
  expect(await overflow(page)).toBe(0)

  // No game yet: one line.
  await page.route('**/api/championship/stats', (route) => route.fulfill({ json: { games: 0, byRole: [], champions: [] } }))
  await page.reload()
  await expect(page.getByText('Nenhum jogo do campeonato registrado ainda.')).toBeVisible()
})

test('shows a player\'s ranked lane matchups, most games first', async ({ page, request }) => {
  await fakeCards(page)
  const id = await playerId(request, 'Pitbull')
  await page.route(`**/api/players/${id}/matchups*`, (route) =>
    route.fulfill({
      json: {
        position: 'jungle',
        games: 180,
        minGames: 5,
        matchups: [
          { champion: { id: 'LeeSin', name: 'Lee Sin' }, games: 24, wins: 15 },
          { champion: { id: 'Viego', name: 'Viego' }, games: 9, wins: 3 },
        ],
      },
    }),
  )
  await page.goto(`/jogadores/${id}-pitbull?de=gen&visao=ranqueadas`)
  const table = page.getByRole('table', { name: 'Confrontos de rota como Jungle' })
  await expect(table.locator('tbody tr')).toHaveText([/Lee Sin\s*24\s*15V-9D\s*63%/, /Viego\s*9\s*3V-6D\s*33%/])
  await expect(page.getByText('Quem você enfrentou na sua rota em 180 ranqueadas com oponente conhecido')).toBeVisible()
  expect(await overflow(page)).toBe(0)
})

test('shows a player\'s ranked records with the game each was set in', async ({ page, request }) => {
  await fakeCards(page)
  const id = await playerId(request, 'Pitbull')
  await page.route(`**/api/players/${id}/records`, (route) =>
    route.fulfill({
      json: {
        since: '2026-02-22T21:40:00Z',
        games: 200,
        records: [
          { key: 'kills', value: 17, game: RECORD_GAME },
          { key: 'damage', value: 61204, game: { ...RECORD_GAME, matchId: 'BR1_2', win: false, champion: { id: 'Velkoz', name: "Vel'Koz" } } },
          { key: 'pentakills', value: 2, game: { ...RECORD_GAME, queue: 'flex' } },
        ],
      },
    }),
  )
  await page.goto(`/jogadores/${id}-pitbull?de=gen&visao=ranqueadas`)
  const block = page.getByRole('region', { name: 'Recordes nas ranqueadas' })
  await expect(block).toContainText('nas 200 ranqueadas desde 22 de fev. de 2026')
  await expect(block).toContainText('Mais abates')
  await expect(block).toContainText('17')
  await expect(block).toContainText('Jinx · Solo/Duo · 12 de mar. de 2026')
  await expect(block).toContainText('61.204')
  await expect(block).toContainText("Vel'Koz")
  await expect(block.getByText('Derrota')).toBeVisible()
  await expect(block).toContainText('Última: Jinx')
  expect(await overflow(page)).toBe(0)
})

// Badges (docs/players.md, Stats views — item 3): a game's from what the
// match keeps, a profile's from a headline tile well past the typical.
test('shows positive badges on game rows and on a headline tile', async ({ page, request }) => {
  await fakeCards(page)
  const id = await playerId(request, 'Pitbull')
  await page.goto(`/jogadores/${id}-pitbull?de=gen&detalhes=ranqueadas&visao=ranqueadas`)
  const panel = page.getByRole('dialog', { name: 'Mais detalhes · Pitbull' })
  const games = panel.getByRole('table', { name: 'Últimos jogos, do mais novo ao mais antigo' })
  const rows = gameRows(games)
  const first = rows.nth(0)
  await expect(first.getByText('Pentakill')).toHaveAttribute('title', '2 pentakills neste jogo.')
  await expect(first.getByText('First Blood')).toHaveAttribute('title', 'Participou do First Blood, o primeiro abate do jogo.')
  await expect(rows.nth(1).locator('.game-list__badges')).toHaveCount(0)
  // End-of-game gold: against the lane and the team's, each only when known.
  await expect(first).toContainText('-1,2 mil vs rota · time +4 mil')
  await expect(rows.nth(1)).toContainText('time +4 mil')
  await expect(rows.nth(1)).not.toContainText('vs rota')
  await expect(rows.nth(2).locator('.game-list__gold')).toHaveCount(0)
  await panel.getByRole('button', { name: 'Fechar' }).click()
  // Jungle's gank kills: 2.1 against a typical 1.8, 17% above — a badge; the
  // other tiles stay under 15%.
  const tiles = page.locator('.headline-tiles')
  await expect(tiles.getByText('Gankador')).toHaveAttribute('title', /^Gankador: 2,1 · típico 1,8/)
  await expect(tiles.locator('.headline-tile__badge')).toHaveCount(1)
})

// Played together (docs/players.md, Stats views — item 6): visible to a
// visitor once the player chose it; the player makes the choice on their
// own page.
test('shows who a player queued with, and lets the player choose it', async ({ page, request }) => {
  await fakeCards(page)
  const id = await playerId(request, 'Pitbull')
  const gala = { id: 7, slug: 'gala', nickname: 'Gala', team: { id: 2, tag: 'GEN', name: 'Geralmente é Noob', color: '#c8aa6e', textColor: '#1c1c1c' }, games: 12, wins: 8 }
  let shown = true
  await page.route(`**/api/players/${id}/together`, (route) => route.fulfill({ json: { shown, players: shown ? [gala] : [] } }))
  await page.goto(`/jogadores/${id}-pitbull?de=gen&visao=ranqueadas`)
  const block = page.getByRole('region', { name: 'Jogaram juntos' })
  await expect(block.getByRole('link', { name: 'Gala' })).toHaveAttribute('href', '/jogadores/7-gala')
  await expect(block).toContainText('12 partidas juntos · 8 vitórias')
  await expect(block.getByRole('checkbox')).toHaveCount(0) // a visitor makes no choice

  // Not chosen yet: a visitor sees no block at all.
  shown = false
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Recordes nas ranqueadas' })).toBeVisible()
  await expect(block).toHaveCount(0)

  // The player, signed in: the choice, saved with one request.
  const sent: unknown[] = []
  let shares = false
  await page.route('**/api/me', (route) =>
    route.fulfill({
      json: { user: { id: 1, discordId: '1', name: 'Pitbull', avatarUrl: '' }, roles: [], player: { id, slug: 'pitbull', nickname: 'Pitbull', riotId: 'pitbull#cat' }, presides: null, settings: { sharesTeammates: shares } },
    }),
  )
  await page.route('**/api/me/settings', (route) => {
    sent.push(route.request().postDataJSON())
    shares = true
    shown = true
    return route.fulfill({ status: 204 })
  })
  await page.reload()
  const choice = block.getByRole('checkbox', { name: 'Mostrar com quem eu jogo ranqueadas' })
  await expect(choice).not.toBeChecked()
  await expect(block).toContainText('Aparece só entre dois jogadores da liga que permitiram')
  await choice.check()
  await expect(choice).toBeChecked()
  expect(sent).toEqual([{ sharesTeammates: true }])
  await expect(block.getByRole('link', { name: 'Gala' })).toBeVisible()
})

// Pagination (docs/players.md, Stats views — item 8): "show more" appends
// the next page until every game shows.
test('shows more games page by page', async ({ page, request }) => {
  await fakeCards(page)
  const id = await playerId(request, 'Pitbull')
  const more = [0, 1].map((i) => ({ ...GAMES.ranked[0], matchId: `BR1_9${i}`, playedAt: `2026-11-2${8 - i}T20:00:00Z`, badges: [] }))
  const offsets: string[] = []
  await page.route('**/api/players/*/games?*', (route) => {
    const url = new URL(route.request().url())
    if (url.searchParams.get('view') === 'league') return route.fulfill({ json: { view: 'league', games: GAMES.league, offset: 0, total: 2 } })
    const offset = url.searchParams.get('offset') ?? '0'
    offsets.push(offset)
    return route.fulfill({ json: { view: 'ranked', games: offset === '0' ? GAMES.ranked : more, offset: Number(offset), total: 5 } })
  })
  await page.goto(`/jogadores/${id}-pitbull?de=gen&detalhes=ranqueadas`)
  const panel = page.getByRole('dialog', { name: 'Mais detalhes · Pitbull' })
  const games = panel.getByRole('table', { name: 'Últimos jogos, do mais novo ao mais antigo' })
  await expect(gameRows(games)).toHaveCount(3)
  const button = panel.getByRole('button', { name: 'Mostrar mais (3 de 5)' })
  await button.click()
  await expect(gameRows(games)).toHaveCount(5)
  await expect(games.locator('.game-list__day')).toHaveCount(5)
  await expect(panel.getByRole('button', { name: /^Mostrar mais/ })).toHaveCount(0)
  expect(offsets).toEqual(['0', '3'])
})

// Comparing two cards (docs/players.md, Compare): the call on top opens
// it, thumbnails fill the two slots (filtered by team), the role and the
// view switch, the radar names both players, and the close button closes it.
test('compares two cards', async ({ page }, info) => {
  await page.goto('/jogadores')
  await expect(page.getByRole('button', { name: /Comparar cartinhas/ })).toBeVisible()
  if (process.env.SHOTS) await page.screenshot({ path: `../tmp/shots/compare-cta-${info.project.name}.png` })
  await page.getByRole('button', { name: /Comparar cartinhas/ }).click()
  await expect(page.getByRole('heading', { name: 'Comparar cartinhas' })).toBeVisible()
  const picker = page.getByRole('group', { name: /Toque na carta do jogador 1/ })
  const lanes = picker.getByRole('group', { name: 'Filtrar por função no campeonato' })
  await lanes.getByRole('button', { name: 'Jungle' }).click()
  await expect(picker.getByRole('button', { name: 'Pitbull' })).toBeVisible()
  await expect(picker.getByRole('button', { name: 'Bigode' })).toHaveCount(0)
  await lanes.getByRole('button', { name: 'Todas' }).click()
  await picker.getByRole('button', { name: 'Geralmente é Noob' }).click()
  if (process.env.SHOTS) await page.screenshot({ path: `../tmp/shots/compare-pick-${info.project.name}.png`, fullPage: true })
  await picker.getByRole('button', { name: 'Pitbull' }).click()
  await page.getByRole('group', { name: /Toque na carta do jogador 2/ }).getByRole('button', { name: 'Todos' }).click()
  await page.getByRole('group', { name: /Toque na carta do jogador 2/ }).getByRole('button', { name: 'Bigode' }).click()
  await expect(page).toHaveURL(/comparar=\d+%2C\d+|comparar=\d+,\d+/)
  const table = page.locator('.compare__table')
  await expect(table.getByRole('columnheader', { name: 'Pitbull' })).toBeVisible()
  await expect(table.getByRole('columnheader', { name: 'Bigode' })).toBeVisible()
  await expect(page.locator('.radar .legend__item')).toHaveCount(2)
  await page.getByRole('group', { name: 'Qual função comparar' }).getByRole('button', { name: 'Geral' }).click()
  await expect(page).toHaveURL(/funcao=geral/)
  await page.getByRole('button', { name: 'Campeonato', exact: true }).click()
  await expect(page).toHaveURL(/visao=campeonato/)
  expect(await overflow(page)).toBeLessThanOrEqual(0)
  await page.getByRole('button', { name: 'Ranqueadas', exact: true }).click()
  await page.getByRole('group', { name: 'Qual função comparar' }).getByRole('button', { name: 'Principal' }).click()
  await page.waitForTimeout(1200) // the radar grows from the centre
  if (process.env.SHOTS) await page.screenshot({ path: `../tmp/shots/compare-ranked-${info.project.name}.png`, fullPage: true })
  expect(await overflow(page)).toBeLessThanOrEqual(0)
  await page.getByRole('button', { name: 'Fechar comparação' }).click()
  await expect(page.getByRole('button', { name: /Comparar cartinhas/ })).toBeVisible()
})
