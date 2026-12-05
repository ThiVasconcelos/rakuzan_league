import { expect, type Page, test } from '@playwright/test'

// Runs on every project in playwright.config.ts: two phones and a desktop.

test.beforeEach(async ({ page }) => {
  await page.goto('/')
  await expect(page.locator('.series').first()).toBeVisible()
})

function overflow(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

// Wednesday of round 4, in the season's timezone.
const ROUND_4_WEDNESDAY = new Date('2027-01-13T12:00:00-03:00')

// Agrees the first series of each given round at that time, then opens the
// month view. Round 1 opens with Já Deu Gala × Mandioquinha Palha, round 4
// with Já Deu Gala × Geralmente é Noob.
async function agreeAndShowMonths(page: Page, times: Record<number, string>) {
  await page.route('**/api/season', async (route) => {
    const response = await route.fetch()
    const season = await response.json()
    const round = (n: number) =>
      season.stages.find((s: { kind: string; number: number }) => s.kind === 'round' && s.number === n)
    for (const [n, scheduledAt] of Object.entries(times)) {
      Object.assign(round(Number(n)).series[0], { scheduledAt, status: 'scheduled' })
    }
    await route.fulfill({ response, json: season })
  })
  await page.reload()
  const calendar = page.locator('#calendar')
  await calendar.getByRole('group', { name: 'Mostrar calendário como' }).getByRole('button', { name: 'Calendário' }).click()
  return calendar
}

// Wed 09/12 and Thu 14/01, both at 21:00 in the season's timezone.
const DECEMBER_9 = '2026-12-10T00:00:00Z'
const JANUARY_14 = '2027-01-15T00:00:00Z'

test('has no horizontal overflow', async ({ page }) => {
  expect(await overflow(page)).toBe(0)
})

test('shows the standings, every series and the bracket', async ({ page }) => {
  const standings = page.getByRole('table', { name: 'Classificação da fase de pontos' })
  await expect(standings.locator('tbody tr')).toHaveCount(6)
  await expect(page.locator('#schedule .series')).toHaveCount(15)
  await expect(page.locator('#playoffs .series')).toHaveCount(2)
  await expect(page.locator('#playoffs')).toContainText('2º colocado')
  await expect(page.locator('#schedule')).toContainText('Pausa de')
})

test('ends every page with the legal notice and the signature', async ({ page }) => {
  for (const path of ['/', '/jogadores', '/participar', '/admin']) {
    if (path !== '/') await page.goto(path)
    const footer = page.getByRole('contentinfo')
    await expect(footer).toContainText("isn't endorsed by Riot Games")
    await expect(footer).toContainText('made by pitbull#cat 2026')
  }
})

test('switches language and remembers it', async ({ page }) => {
  await page.getByRole('button', { name: 'Switch to English' }).click()
  await expect(page.getByRole('heading', { level: 2, name: 'Standings' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')

  await page.reload()
  await expect(page.getByRole('heading', { level: 2, name: 'Standings' })).toBeVisible()
})

test('navigates to a section and to the players page from the nav', async ({ page }) => {
  const menu = page.getByRole('button', { name: 'Menu' })
  const openMenu = async () => {
    if (await menu.isVisible()) {
      await menu.click()
      await expect(menu).toHaveAttribute('aria-expanded', 'true')
    }
  }
  const nav = page.getByRole('navigation', { name: 'Principal' })
  const link = (name: string) => nav.getByRole('link', { name, exact: true })
  await expect(nav.locator('.nav__link')).toHaveText(['Tabela', 'Jogos', 'Calendário', 'Playoffs', 'Jogadores', 'Regras'])

  await openMenu()
  await link('Calendário').click()
  await expect(page.getByRole('heading', { level: 2, name: 'Calendário' })).toBeInViewport()
  await openMenu()
  await link('Regras').click()
  await expect(page.getByRole('heading', { level: 2, name: 'Formato e regras' })).toBeInViewport()

  await openMenu()
  await link('Jogadores').click()
  await expect(page).toHaveURL(/\/jogadores$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Jogadores' })).toBeVisible()
  await expect(nav.locator('.nav__link[aria-current="page"]')).toHaveText('Jogadores')
})

test('shows the calendar as months with ball markers and remembers the view', async ({ page }) => {
  const calendar = page.locator('#calendar')
  const views = calendar.getByRole('group', { name: 'Mostrar calendário como' })
  const asList = views.getByRole('button', { name: 'Lista' })
  const asMonths = views.getByRole('button', { name: 'Calendário' })
  await expect(asList).toHaveAttribute('aria-pressed', 'true')
  await expect(calendar.locator('.timeline')).toBeVisible()

  await asMonths.click()
  await expect(asMonths).toHaveAttribute('aria-pressed', 'true')
  await expect(asList).toHaveAttribute('aria-pressed', 'false')
  // One grid per month the season touches; weeks start on Monday.
  await expect(calendar.getByRole('table')).toHaveCount(3)
  await expect(calendar.locator('.cal__title')).toHaveText(['dezembro 2026', 'janeiro 2027', 'fevereiro 2027'])
  await expect(calendar.locator('.cal__weekday').first()).toContainText('segunda-feira')
  // Every mandatory weekend day carries a ball, and the legend explains it.
  const weekendDays = await calendar.locator('.cal__day--weekend').count()
  expect(weekendDays).toBeGreaterThan(0)
  await expect(calendar.locator('.cal__day--weekend .ball')).toHaveCount(weekendDays)
  await expect(calendar.getByRole('list', { name: 'Legenda do calendário' })).toContainText('Fim de semana obrigatório')
  expect(await overflow(page)).toBe(0)

  await page.reload()
  await expect(asMonths).toHaveAttribute('aria-pressed', 'true')
  await expect(calendar.getByRole('table')).toHaveCount(3)
})

test('marks the past, this week and what comes next', async ({ page }) => {
  await page.clock.setFixedTime(ROUND_4_WEDNESDAY)
  await page.reload()
  const timeline = page.locator('#calendar .timeline')
  const item = (title: string) =>
    timeline.getByRole('listitem').filter({ has: page.getByRole('heading', { name: title, exact: true }) })

  await expect(item('Rodada 3')).toContainText('Já passou')
  await expect(item('Pausa')).toContainText('Já passou')
  await expect(item('Rodada 4')).toContainText('Esta semana')
  await expect(item('Rodada 5')).toContainText('A seguir')
  await expect(item('Semifinal')).not.toContainText(/Já passou|Esta semana|A seguir/)
  expect(await overflow(page)).toBe(0)
})

test('shows the teams of a day with an agreed time', async ({ page }) => {
  await page.clock.setFixedTime(ROUND_4_WEDNESDAY)
  const calendar = await agreeAndShowMonths(page, { 4: JANUARY_14 })

  // A word between the teams: screen readers read "×" as "times".
  const day = calendar.getByRole('button', { name: /Série marcada:\s*Já Deu Gala contra Geralmente é Noob\s*21:00/ })
  await expect(day).toContainText('14')
  await expect(calendar.locator('[aria-current="date"]')).toContainText('13')
  await day.focus()
  await expect(calendar.locator('.cal__tooltip')).toContainText('21:00')
  expect(await overflow(page)).toBe(0)
})

test('keeps one tooltip open across months on tap', async ({ page, hasTouch }) => {
  test.skip(!hasTouch, 'needs a touch screen')
  const calendar = await agreeAndShowMonths(page, { 1: DECEMBER_9, 4: JANUARY_14 })
  const tooltip = calendar.locator('.cal__tooltip')

  // WebKit does not focus a tapped button, so no blur closes the first one.
  await calendar.getByRole('button', { name: /Já Deu Gala contra Mandioquinha Palha/ }).tap()
  await expect(tooltip).toHaveCount(1)
  await expect(tooltip).toContainText('09/12')
  await calendar.getByRole('button', { name: /Já Deu Gala contra Geralmente é Noob/ }).tap()
  await expect(tooltip).toHaveCount(1)
  await expect(tooltip).toContainText('14/01')

  await calendar.locator('.cal__title').first().tap()
  await expect(tooltip).toHaveCount(0)
})

test('lets the mouse reach the tooltip and Escape dismiss it', async ({ page, hasTouch }) => {
  test.skip(hasTouch, 'needs a mouse')
  const calendar = await agreeAndShowMonths(page, { 4: JANUARY_14 })
  const day = calendar.getByRole('button', { name: /Já Deu Gala contra Geralmente é Noob/ })
  const tooltip = calendar.locator('.cal__tooltip')

  // Mid-screen, so the tooltip below the day is on screen too (instant: the page scrolls smoothly).
  await day.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'instant' }))
  // Hovered: it stays while the mouse moves down from the day onto it.
  await day.hover()
  await expect(tooltip).toContainText('21:00')
  const from = await day.boundingBox()
  const to = await tooltip.boundingBox()
  if (!from || !to) throw new Error('day or tooltip not laid out')
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 8 })
  await expect(tooltip).toBeVisible()
  // Escape dismisses it, though focus is not on the day.
  await page.keyboard.press('Escape')
  await expect(tooltip).toHaveCount(0)
  // Hovered again, it closes once the mouse leaves both.
  await day.hover()
  await expect(tooltip).toHaveCount(1)
  await page.mouse.move(from.x + from.width / 2, from.y - from.height)
  await expect(tooltip).toHaveCount(0)

  // Focused: the mouse passing over the day and leaving keeps it open.
  await day.focus()
  await day.hover()
  await page.mouse.move(from.x + from.width / 2, from.y - from.height)
  await expect(tooltip).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(tooltip).toHaveCount(0)
})

// The e2e server has sign-in on with a fake Discord client (playwright.config.ts),
// so the nav offers it; a signed-in user comes from answering /api/me here.
test('offers Discord sign-in on the bar, down to 320px', async ({ page }) => {
  const signIn = page.getByRole('link', { name: 'Entrar com Discord' })
  await expect(signIn).toBeVisible()
  await expect(signIn).toHaveAttribute('href', '/api/auth/discord/login')
  expect(await overflow(page)).toBe(0)

  // The narrowest phone: brand, language, account and menu still share the bar.
  await page.setViewportSize({ width: 320, height: 640 })
  await expect(signIn).toBeInViewport()
  await expect(page.getByRole('button', { name: 'Switch to English' })).toBeInViewport()
  expect(await overflow(page)).toBe(0)
})

test('opens the account and signs out', async ({ page }) => {
  const avatar = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7'
  await page.route('**/api/me', (route) =>
    route.fulfill({ json: { user: { id: 1, discordId: '1', name: 'Tester', avatarUrl: avatar }, roles: [] } }),
  )
  await page.reload()

  await page.getByRole('button', { name: 'Tester, sua conta' }).click()
  const dialog = page.getByRole('dialog', { name: 'Sua conta' })
  await expect(dialog).toContainText('Você entrou pelo Discord como Tester.')
  expect(await overflow(page)).toBe(0)
  // The real server ends the (cookie-less) session; the nav offers sign-in again.
  await dialog.getByRole('button', { name: 'Sair' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Entrar com Discord' })).toBeVisible()
})

test('explains a failed sign-in once', async ({ page }) => {
  await page.goto('/?authError=access_denied')
  const dialog = page.getByRole('dialog', { name: 'Não foi possível entrar' })
  await expect(dialog).toContainText('O login foi cancelado no Discord.')
  await expect(page).not.toHaveURL(/authError/)
  expect(await overflow(page)).toBe(0)

  await dialog.getByRole('button', { name: 'Fechar' }).click()
  await expect(dialog).toHaveCount(0)
  await page.reload()
  await expect(page.locator('.series').first()).toBeVisible()
  await expect(page.getByRole('dialog')).toHaveCount(0)
})
