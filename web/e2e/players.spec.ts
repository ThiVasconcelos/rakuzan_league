import { type APIRequestContext, expect, type Locator, type Page, test } from '@playwright/test'
import { details, fakeCards, GAMES, patch, STATS, v2List, v2Profile } from './harness/cards.ts'

// The players page, the player page, card v2 and "Mais detalhes"
// (docs/players.md), on every project. The e2e server collects no Riot
// data and has no championship game: cards and details are faked
// (harness/cards.ts).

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
  await expect(card.getByRole('table')).toContainText('Farm7469')
  // Each axis label is a button that says every series' value.
  await expect(
    card.getByRole('button', { name: 'Farm: Ranqueadas 74, 8,3 CS/min; Campeonato 69, 7,9 CS/min', exact: true }),
  ).toBeVisible()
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
    v2Profile(body)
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
function radarFaults(card: Locator): Promise<string[]> {
  return card.locator('.player-card__scroll').evaluate((scroll) => {
    const faults: string[] = []
    const labels = [...scroll.querySelectorAll('.radar__label')].map((el) => ({ name: el.textContent, box: el.getBoundingClientRect() }))
    const frame = scroll.getBoundingClientRect()
    const below = scroll.querySelector('.radar + .player-card__note')?.getBoundingClientRect()
    labels.forEach(({ name, box }, i) => {
      for (const other of labels.slice(i + 1)) {
        const b = other.box
        if (box.left < b.right - 1 && b.left < box.right - 1 && box.top < b.bottom - 1 && b.top < box.bottom - 1) faults.push(`${name} covers ${other.name}`)
      }
      if (box.left < frame.left - 1 || box.right > frame.right + 1) faults.push(`${name} is past the card's edge`)
      if (below && box.bottom > below.top + 1) faults.push(`${name} covers the line under the chart`)
    })
    if (scroll.scrollWidth > scroll.clientWidth) faults.push(`the back pans ${scroll.scrollWidth - scroll.clientWidth}px sideways`)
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
  const front = await size(card)
  expect(front.height / front.width).toBeCloseTo(88 / 63, 1)

  await card.getByRole('button', { name: 'Desempenho' }).click()
  await expect(card).toHaveAttribute('data-flipped', 'true')
  expect(await size(card)).toEqual(front)

  // Ranked first: the label shows its score and, on a standard axis, the real value.
  await expect(card.locator('.radar__label')).toHaveCount(9)
  await expect(card.locator('.radar__series circle')).toHaveCount(9)
  const farm = card.getByRole('button', { name: /^Farm:/ })
  await expect(farm).toContainText('74')
  await expect(farm).toContainText('8,3 CS/min')
  const gold = card.getByRole('button', { name: 'Ouro: Ranqueadas 71, 452 ouro/min; Campeonato 69, 448 ouro/min', exact: true })
  await expect(gold).toContainText('71')
  await expect(gold).toContainText('452 ouro/min')
  await expect(card.getByRole('button', { name: /^Luta:/ })).not.toContainText('/min') // league-referenced: the score only
  await page.mouse.move(0, 0) // no tilt
  await expect.poll(() => radarFaults(card)).toEqual([])
  const views = card.getByRole('group', { name: 'Série' })
  await expect(views.getByRole('button', { name: 'Ranqueadas' })).toHaveAttribute('aria-pressed', 'true')
  await expect(card).toContainText('Mediana dos seus 200 jogos ranqueados como Jungle')

  // The championship series: typed games have no early game, precision or evasion.
  await views.getByRole('button', { name: 'Campeonato' }).click()
  await expect(farm).toContainText('69')
  await expect(farm).toContainText('7,9 CS/min')
  const precision = card.getByRole('button', { name: /^Precisão:/ })
  await expect(precision).toContainText('—')
  await expect(precision).toHaveAccessibleName(/Campeonato: sem dados/)
  await expect(card).toContainText('Média dos seus 4 jogos do campeonato como Jungle')
  await expect(card.getByText('Precisão em destaque · 81 (Ranqueadas)')).toBeVisible()
  expect(await size(card)).toEqual(front)
  expect(await overflow(page)).toBe(0)

  // The design's floor: the nine labels and a long highlight still fit.
  await page.setViewportSize({ width: 320, height: 700 })
  await expect.poll(() => radarFaults(card)).toEqual([])
  await views.getByRole('button', { name: 'Ranqueadas' }).click()
  await expect.poll(() => radarFaults(card)).toEqual([])
  await expect(card.getByText('65% de vitórias com Nunu e Willump em 20 partidas')).toBeVisible()
  expect(await overflow(page)).toBe(0)
})

test('leaves farming out for a support, and still says what the axis is', async ({ page, request }) => {
  const id = await playerId(request, 'Jovi')
  await page.goto(`/jogadores/${id}-jovi?de=gen`)
  const card = page.getByRole('article', { name: 'Jovi' })
  await card.getByRole('button', { name: 'Desempenho' }).click()
  await expect(card.locator('.radar__label')).toHaveCount(9)
  await expect(card.locator('.radar__series circle')).toHaveCount(8) // a gap, never a 0
  const farm = card.getByRole('button', { name: 'Farm: Ranqueadas: não se aplica a esta posição', exact: true })
  await expect(farm).toContainText('—')
  await expect(farm).toHaveAccessibleDescription(/Suporte: não se aplica\. Eixo padrão/)
  await expect(card.getByRole('button', { name: /^Ouro:/ })).toContainText('318 ouro/min')
  await expect(card.getByText('Visão em destaque · 82 (Ranqueadas)')).toBeVisible()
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
  await expect(card.getByText('Nenhum jogo do campeonato ainda: só a série das ranqueadas.')).toBeVisible()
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
  await page.goto(`/jogadores/${id}-pitbull?de=gen`)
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

  // The map's text alternative: counts by zone; each kind toggles.
  const zones = panel.getByRole('table', { name: 'Por região do mapa' })
  await expect(zones.getByRole('row', { name: /Rota do topo/ })).toContainText('1')
  await expect(zones.getByRole('row', { name: /Rio/ })).toBeVisible()
  const deaths = panel.getByRole('button', { name: '2 mortes' })
  await deaths.click()
  await expect(deaths).toHaveAttribute('aria-pressed', 'false')
  await expect(panel.locator('.rift-map__death')).toHaveCount(0)

  // The latest games.
  const games = panel.getByRole('table', { name: 'Últimos jogos, do mais novo ao mais antigo' })
  await expect(games.getByRole('row')).toHaveCount(4)
  await expect(games).toContainText('5/2/9')
  expect(await overflow(page)).toBe(0)
  expect(await panel.locator('.details-panel__body').evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)
  // At the design's floor the table still fits, its icons square.
  await page.setViewportSize({ width: 320, height: 700 })
  await expect.poll(() => panel.locator('.details-panel__body').evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)
  const icon = await games.locator('.champ-row__icon').first().boundingBox()
  expect(Math.round(icon?.width ?? 0)).toBe(Math.round(icon?.height ?? -1))

  // The championship view replaces the URL's view; Back closes the panel.
  await panel.getByRole('button', { name: 'Campeonato', exact: true }).click()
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
  await expect(panel.getByRole('button', { name: 'Campeonato', exact: true })).toHaveAttribute('aria-pressed', 'true')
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
  await page.goto(`/jogadores/${id}-pitbull?de=gen`)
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
  await expect(games.getByRole('row')).toHaveCount(2)
  await expect(games).toContainText("Vel'Koz")

  // The other view keeps a champion it offers, any count; drops one it does not.
  await panel.getByRole('button', { name: 'Campeonato', exact: true }).click()
  await expect(page).toHaveURL(/[?&]detalhes=campeonato&campeao=Velkoz/)
  await expect(summary).toContainText("Média do seu 1 jogo do campeonato como Jungle com Vel'Koz")
  await filter.getByRole('button', { name: 'Shyvana, 1 jogo' }).click()
  await expect(summary).toContainText('Média do seu 1 jogo do campeonato como Jungle com Shyvana')
  await panel.getByRole('button', { name: 'Ranqueadas', exact: true }).click()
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
  await expect(page).toHaveURL(/\?de=gen$/)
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
  await expect(card).toContainText('Média dos seus 7 jogos do campeonato como Mid')
  expect(await overflow(page)).toBe(0)
})

test('gives every mini card one size, the Nota in its corner', async ({ page }) => {
  await page.goto('/jogadores')
  const group = page.locator('#gen')
  const cards = group.locator('.mini-card')
  await expect(cards).toHaveCount(6)
  await expect(group.getByRole('link', { name: /Pitbull Nota Rakuzan 68/ })).toBeVisible()
  await expect(group.getByRole('link', { name: /Bigode Nota Rakuzan ainda sem valor/ })).toContainText('–')
  const sizes = await cards.evaluateAll((els) =>
    els.map((el) => `${Math.round(el.getBoundingClientRect().width)}x${Math.round(el.getBoundingClientRect().height)}`),
  )
  expect(new Set(sizes).size).toBe(1)
})
