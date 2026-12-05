import { expect, type Page, test } from '@playwright/test'
import { parseTime } from '../src/dates.ts'

// Runs on every project in playwright.config.ts: two phones and a desktop.

function overflow(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

// Round 1 opens with Já Deu Gala × Mandioquinha Palha, then Muxxi e Koitados
// × Kono. This decides them (a win and a walkover win for the second team)
// and leaves the third awaiting its result, so every chip kind shows.
async function withResults(page: Page) {
  await page.route('**/api/season', async (route) => {
    const response = await route.fetch()
    const season = await response.json()
    const [win, walkover, pending] = season.stages.find(
      (s: { kind: string; number: number }) => s.kind === 'round' && s.number === 1,
    ).series
    Object.assign(win, { status: 'finished', scoreA: 2, scoreB: 1, winnerId: win.teamA })
    Object.assign(walkover, { status: 'walkover', scoreA: 0, scoreB: 2, winnerId: walkover.teamB })
    Object.assign(pending, { status: 'awaiting_result' })
    season.progress.closed = 2
    await route.fulfill({ response, json: season })
  })
  await page.goto('/')
  await expect(page.locator('.series').first()).toBeVisible()
}

test('puts an icon beside every status chip label', async ({ page }) => {
  await withResults(page)
  const chips = page.locator('#schedule .chip, #playoffs .chip, #standings .chip')
  // 17 series plus 6 standings rows, once results exist.
  await expect(chips).toHaveCount(23)
  const bare = await chips.evaluateAll((all) =>
    all.filter((chip) => chip.querySelectorAll(':scope > svg.icon').length !== 1 || !chip.textContent?.trim()),
  )
  expect(bare).toHaveLength(0)
  await expect(page.locator('#schedule .series').first().locator('.chip')).toHaveText('Finalizada')
})

test('edges a decided series in the winner color and links the teams', async ({ page }) => {
  await withResults(page)
  const [win, walkover] = [page.locator('#schedule .series').nth(0), page.locator('#schedule .series').nth(1)]
  await expect(win).toHaveClass(/series--won-a/)
  await expect(win.locator('.series__team--winner')).toContainText('Já Deu Gala')
  await expect(walkover).toHaveClass(/series--won-b/)
  await expect(walkover.locator('.series__team--winner')).toContainText('Kono')
  await expect(page.locator('#schedule .series').nth(2)).not.toHaveClass(/series--won/)

  const standingsLink = page.locator('#standings').getByRole('link', { name: 'Já Deu Gala' })
  await expect(standingsLink).toHaveAttribute('href', '/jogadores#jdg')
  await win.getByRole('link', { name: 'Mandioquinha Palha' }).click()
  await expect(page).toHaveURL(/\/jogadores#mdp$/)
})

test('keeps the tag-only standings links a 44px target on touch screens', async ({ page }) => {
  await page.goto('/')
  test.skip(!(await page.evaluate(() => matchMedia('(pointer: coarse)').matches)), 'a fine pointer')
  const links = page.locator('#standings .team-link')
  await expect(links).toHaveCount(6)
  const heights = await links.evaluateAll((all) => all.map((link) => link.getBoundingClientRect().height))
  for (const height of heights) expect(height).toBeGreaterThanOrEqual(44)
})

test('shows a skeleton of the page while the season loads', async ({ page }) => {
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/api/season', async (route) => {
    await gate
    await route.continue()
  })
  await page.goto('/')

  const main = page.locator('main[aria-busy="true"]')
  await expect(main.locator('.skeleton').first()).toBeVisible()
  await expect(main.getByRole('status')).toHaveText('Carregando…')
  // What never depends on data is already there.
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Rakuzan')
  await expect(page.getByRole('heading', { level: 2, name: 'Classificação' })).toBeVisible()
  expect(await overflow(page)).toBe(0)

  release()
  await expect(page.locator('.series').first()).toBeVisible()
  await expect(page.locator('.skeleton')).toHaveCount(0)
  await expect(page.locator('main[aria-busy]')).toHaveCount(0)
})

test('reveals series as their stage comes into view, at once under reduced motion or in print', async ({ page }) => {
  await page.goto('/')
  await expect(page.locator('.series').first()).toBeVisible()
  const final = page.locator('#playoffs .stage').last()
  await expect(final).toHaveAttribute('data-reveal', 'waiting')
  await expect(final.locator('.series')).toHaveCSS('opacity', '0')
  // Printed, every card is there, seen or not.
  await page.emulateMedia({ media: 'print' })
  await expect(final.locator('.series')).toHaveCSS('opacity', '1')
  await page.emulateMedia({ media: 'screen' })
  await final.scrollIntoViewIfNeeded()
  await expect(final).toHaveAttribute('data-reveal', 'shown')
  await expect(final.locator('.series')).toHaveCSS('opacity', '1')

  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.reload()
  await expect(page.locator('#playoffs .stage').last()).toHaveAttribute('data-reveal', 'waiting')
  await expect(page.locator('#playoffs .series').last()).toHaveCSS('opacity', '1')
})

test('formats numbers in the active language', async ({ page }) => {
  await page.goto('/e2e/harness/picker.html')
  const numbers = page.getByTestId('numbers').getByRole('listitem')
  await expect(numbers).toHaveText(['8,1', '52,3%', '-3', '12.345,6'])
  await page.getByRole('button', { name: 'Switch to English' }).click()
  await expect(numbers).toHaveText(['8.1', '52.3%', '-3', '12,345.6'])
})

test.describe('date-time picker', () => {
  // Wednesday of round 4, in the season's timezone; the harness allows its week, Mon 11 – Sun 17/01.
  test.beforeEach(async ({ page }) => {
    await page.clock.setFixedTime(new Date('2027-01-13T12:00:00-03:00'))
    await page.goto('/e2e/harness/picker.html')
  })

  test('is operated by keyboard alone', async ({ page }) => {
    const field = page.getByRole('button', { name: /Horário combinado/ })
    await expect(field).toContainText('Escolha dia e horário')
    await expect(page.getByText('Fuso: Horário Padrão de Brasília')).toBeVisible()

    await field.focus()
    await page.keyboard.press('Enter')
    await expect(field).toHaveAttribute('aria-expanded', 'true')
    const grid = page.getByRole('grid', { name: /janeiro/ })
    // Opens on the week's Saturday: games are ideally played on the
    // weekend, which every Saturday and Sunday marks. Today is marked too.
    await expect(grid.getByRole('gridcell', { name: /16 de janeiro de 2027, fim de semana/ })).toBeFocused()
    await expect(grid.locator('.cal__day--weekend')).toHaveCount(10)
    await expect(grid.getByRole('gridcell', { name: /17 de janeiro de 2027, fim de semana/ })).toBeVisible()
    await expect(page.getByText('Fim de semana: o horário preferido para jogar')).toBeVisible()
    await expect(grid.getByRole('gridcell', { name: /13 de janeiro de 2027, Hoje/ })).toHaveAttribute('aria-current', 'date')

    // Arrows move a day; focus never leaves the allowed days.
    await page.keyboard.press('ArrowRight')
    await expect(grid.getByRole('gridcell', { name: /17 de janeiro/ })).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(grid.getByRole('gridcell', { name: /17 de janeiro/ })).toBeFocused()
    await page.keyboard.press('Home')
    await expect(grid.getByRole('gridcell', { name: /11 de janeiro/ })).toBeFocused()
    await page.keyboard.press('ArrowLeft')
    await expect(grid.getByRole('gridcell', { name: /11 de janeiro/ })).toBeFocused()
    await expect(grid.getByRole('gridcell', { name: /10 de janeiro/ })).toHaveAttribute('aria-disabled', 'true')
    await page.keyboard.press('End')
    await expect(grid.getByRole('gridcell', { name: /17 de janeiro/ })).toBeFocused()
    await page.keyboard.press('ArrowLeft')
    await page.keyboard.press('ArrowLeft')
    await page.keyboard.press('Enter')
    await expect(grid.getByRole('gridcell', { name: /15 de janeiro/ })).toHaveAttribute('aria-selected', 'true')
    await expect(field).toContainText('falta o horário')

    // A quick time, then a typed one (digits only, as on a phone keypad).
    await page.keyboard.press('Tab')
    await expect(page.getByRole('button', { name: '19:00', exact: true })).toBeFocused()
    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    await page.keyboard.press('Enter')
    await expect(page.getByRole('button', { name: '21:00', exact: true })).toHaveAttribute('aria-pressed', 'true')
    // 21:00 in São Paulo (UTC−3) is midnight UTC.
    await expect(page.getByTestId('value')).toHaveText('2027-01-16T00:00:00.000Z')

    await page.keyboard.press('Tab')
    await page.keyboard.press('Tab')
    const other = page.getByRole('textbox', { name: 'Outro horário' })
    await expect(other).toBeFocused()
    await other.fill('25:00')
    await page.keyboard.press('Enter')
    await expect(page.getByText('Use hh:mm, por exemplo 21:30.')).toBeVisible()
    await other.fill('2130')
    await page.keyboard.press('Enter')
    await expect(page.getByTestId('value')).toHaveText('2027-01-16T00:30:00.000Z')

    // Esc closes and hands focus back to the field, which shows the pick.
    await page.keyboard.press('Escape')
    await expect(grid).toHaveCount(0)
    await expect(field).toBeFocused()
    await expect(field).toContainText('15/01')
    await expect(field).toContainText('21:30')
    expect(await overflow(page)).toBe(0)
  })

  test('picks by pointer, in English, without overflowing at 320px', async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 640 })
    await page.getByRole('button', { name: 'Switch to English' }).click()
    const field = page.getByRole('button', { name: /Agreed time/ })
    await field.click()
    await expect(page.getByText('Time zone: Brasilia Standard Time')).toBeVisible()
    const grid = page.getByRole('grid', { name: /January/ })
    await expect(grid.getByRole('columnheader').first()).toContainText('Monday')
    // Out of range: not pickable (force: Playwright never clicks a disabled cell itself).
    await grid.getByRole('gridcell', { name: /18 January/ }).click({ force: true })
    await expect(grid.locator('[aria-selected="true"]')).toHaveCount(0)
    // Nor focusable: the keys then act on the day that shows focus.
    await expect(grid.getByRole('gridcell', { name: /18 January/ })).not.toBeFocused()
    await expect(grid.getByRole('gridcell', { name: /16 January 2027, weekend, preferred/ })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(grid.locator('[aria-selected="true"]')).toBeFocused()
    await grid.getByRole('gridcell', { name: /12 January/ }).click()
    await page.getByRole('button', { name: '20:00', exact: true }).click()
    await expect(page.getByTestId('value')).toHaveText('2027-01-12T23:00:00.000Z')
    expect(await overflow(page)).toBe(0)
    await page.getByRole('button', { name: 'Done' }).click()
    await expect(grid).toHaveCount(0)
    await expect(field).toContainText('12/01')
  })
})

// The free time field's rule (dates.ts reTime), table-driven.
test('reads typed times', () => {
  const accepted: [string, string][] = [
    ['21:30', '21:30'],
    ['9:05', '09:05'],
    ['00:00', '00:00'],
    ['23:59', '23:59'],
    ['2130', '21:30'],
    ['905', '09:05'],
    ['213', '02:13'],
    [' 19:00 ', '19:00'],
  ]
  for (const [text, time] of accepted) expect(parseTime(text), text).toBe(time)
  for (const text of ['', '24:00', '21:60', '21:3', '21', 'ab:cd', '21-30', '121:30', '21:300']) {
    expect(parseTime(text), text).toBeNull()
  }
})
