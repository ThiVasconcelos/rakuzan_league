import { type APIRequestContext, expect, type Page, type Route, test } from '@playwright/test'

// The join page (/participar) and the account dialog, on every project. The
// e2e server has sign-in on but no Discord session to give: the signed-in
// user, their requests and every account action are faked here, on top of
// the real seeded rosters. Data Dragon is blocked; the icon check falls back
// to the icon's number.

const AVATAR = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7'
const USER = { id: 1, discordId: '1', name: 'Tester', avatarUrl: AVATAR }
const NOW = '2026-12-04T21:00:00Z'
const NO_REQUESTS = { claims: [], freeAgent: null, teamApplications: [], timezone: 'America/Sao_Paulo' }

// The viewer is abroad: request times still show in the season's timezone.
test.use({ timezoneId: 'Asia/Tokyo' })

interface Player {
  id: number
  nickname: string
  riotId: string | null
  team: { id: number; tag: string; name: string; color: string } | null
}

// The fake account: who is signed in and what they asked for. Tests change
// it as the faked server would.
interface Account {
  player: { id: number; slug: string; nickname: string; riotId: string | null } | null
  requests: Record<string, unknown>
}

async function signIn(page: Page, account: Account) {
  await page.route('**/api/me', (route) => route.fulfill({ json: { user: USER, roles: [], player: account.player } }))
  await page.route('**/api/me/requests', (route) => route.fulfill({ json: account.requests }))
}

async function rosterPlayer(request: APIRequestContext, nickname: string): Promise<Player> {
  const body = await (await request.get('/api/players')).json()
  return body.players.find((p: Player) => p.nickname === nickname)
}

// A claim as GET /api/me/requests and the claim endpoints answer it.
function claimOf(player: Player, change: Record<string, unknown> = {}) {
  const team = player.team && { id: player.team.id, tag: player.team.tag, name: player.team.name, color: player.team.color }
  return {
    id: 41,
    player: { id: player.id, nickname: player.nickname, riotId: player.riotId },
    team,
    status: 'pending',
    method: null,
    iconCheck: true,
    icon: null,
    createdAt: NOW,
    decidedAt: null,
    requestedRiotId: null,
    iconLinks: true,
    proven: false,
    ...change,
  }
}

// Answers one method of a route and lets the others through.
function on(method: string, handler: (route: Route) => Promise<void>) {
  return (route: Route) => (route.request().method() === method ? handler(route) : route.fallback())
}

function overflow(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

test.beforeEach(async ({ page }) => {
  await page.route('https://ddragon.leagueoflegends.com/**', (route) => route.abort())
})

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

test('explains sign-in to a visitor and returns them after it', async ({ page }) => {
  let signedIn = false
  await page.route('**/api/me', (route) =>
    signedIn
      ? route.fulfill({ json: { user: USER, roles: [], player: null } })
      : route.fulfill({ status: 401, json: { error: 'unauthorized' } }),
  )
  await page.route('**/api/me/requests', (route) => route.fulfill({ json: NO_REQUESTS }))
  // Discord's round trip: the server signs the user in and lands on the home page.
  await page.route('**/api/auth/discord/login', (route) => {
    signedIn = true
    return route.fulfill({ contentType: 'text/html', body: "<script>location.replace('/')</script>" })
  })

  await page.goto('/participar')
  await expect(page.getByRole('heading', { level: 1, name: 'Participar' })).toBeVisible()
  // The tour: four steps, the words carrying the meaning.
  const tour = page.getByRole('region', { name: 'Como entrar na liga' })
  await expect(tour.getByRole('listitem')).toHaveCount(4)
  await expect(tour.getByRole('heading', { level: 3 })).toHaveText([/^1\. /, /^2\. /, /^3\. /, /^4\. /])
  const paths = page.getByRole('navigation', { name: 'Como você quer participar' })
  await expect(paths.getByRole('link')).toHaveCount(3)
  const gate = page.getByRole('region', { name: 'Entre com o Discord para continuar' })
  await expect(gate.getByRole('link', { name: 'Entrar com Discord' })).toHaveAttribute('href', '/api/auth/discord/login')
  expect(await overflow(page)).toBe(0)

  await paths.getByRole('link', { name: /Inscrever meu time/ }).click()
  await expect(page).toHaveURL(/\/participar\?via=time#pedido$/)
  await expect(paths.getByRole('link', { name: /Inscrever meu time/ })).toHaveAttribute('aria-current', 'true')

  await gate.getByRole('link', { name: 'Entrar com Discord' }).click()
  await expect(page).toHaveURL(/\/participar\?via=time#pedido$/)
  await expect(page.getByRole('heading', { level: 2, name: 'Inscrever meu time' })).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Sigla' })).toBeVisible()
})

test('claims a player and proves it with the profile icon', async ({ page, request }) => {
  const pitbull = await rosterPlayer(request, 'Pitbull')
  const account: Account = { player: null, requests: NO_REQUESTS }
  await signIn(page, account)
  const claimed = { ...pitbull, riotId: 'pitbull#cat' }
  await page.route('**/api/claims', on('POST', async (route) => {
    expect(route.request().postDataJSON()).toEqual({ playerId: pitbull.id, riotId: '' })
    expect(route.request().headers()['content-type']).toBe('application/json')
    account.requests = { ...NO_REQUESTS, claims: [claimOf(claimed)] }
    await route.fulfill({ status: 201, json: claimOf(claimed) })
  }))
  // The device's clock runs an hour fast (an old phone's daylight saving
  // time): the countdown follows the server's clock, from its Date header.
  const serverNow = Date.now() - 60 * 60_000
  const expiresAt = new Date(serverNow + 15 * 60_000).toISOString()
  await page.route('**/api/claims/41/icon', on('POST', (route) =>
    route.fulfill({ json: { iconId: 7, expiresAt }, headers: { date: new Date(serverNow).toUTCString() } }),
  ))
  let verifies = 0
  await page.route('**/api/claims/41/verify', on('POST', async (route) => {
    if (verifies++ === 0) return route.fulfill({ status: 409, json: { error: 'icon_mismatch' } })
    const approved = claimOf(claimed, { status: 'approved', method: 'icon', icon: null, decidedAt: NOW })
    account.player = { id: pitbull.id, slug: 'pitbull', nickname: 'Pitbull', riotId: 'pitbull#cat' }
    account.requests = { ...NO_REQUESTS, claims: [approved] }
    await route.fulfill({ json: approved })
  }))

  await page.goto('/participar?via=sou-eu')
  const flow = page.getByRole('region', { name: 'Sou eu' })
  await flow.getByRole('searchbox', { name: 'Ache seu jogador' }).fill('pitb')
  await expect(flow.getByRole('button')).toHaveCount(1)
  await expect(flow.getByRole('region', { name: pitbull.team?.name })).toBeVisible()
  expect(await overflow(page)).toBe(0)
  await flow.getByRole('button', { name: /Pitbull/ }).click()

  await expect(flow.getByRole('heading', { name: 'Você é Pitbull?' })).toBeFocused()
  await flow.getByRole('button', { name: 'Sim, sou eu' }).click()

  await expect(flow.getByRole('heading', { name: 'Pedido: você é Pitbull' })).toBeVisible()
  await expect(flow.getByText('Aguardando admin')).toBeVisible()
  await expect(page.getByRole('region', { name: 'Meus pedidos' })).toContainText('Sou eu · Pitbull')
  await flow.getByRole('button', { name: 'Mostrar ícone' }).click()

  await expect(flow.getByRole('timer')).toHaveText(/Expira em 1[45]:\d\d/)
  await expect(flow.getByText('Escolha este ícone (nº 7) e salve.')).toBeVisible()
  await expect(flow.locator('.icon-check__frame')).toHaveText('7') // the image is blocked
  expect(await overflow(page)).toBe(0)

  await flow.getByRole('button', { name: 'Verificar' }).click()
  await expect(flow.getByRole('alert')).toContainText('Ainda vemos outro ícone na sua conta')
  await flow.getByRole('button', { name: 'Verificar' }).click()

  await expect(flow.getByText('Pronto! Você é Pitbull.')).toBeVisible()
  await expect(flow.getByRole('link', { name: 'Ver minha página' })).toHaveAttribute('href', `/jogadores/${pitbull.id}`)
  await expect(page.getByRole('region', { name: 'Meus pedidos' })).toContainText('provado pelo ícone')

  // The nav's account now knows the player.
  await page.getByRole('button', { name: 'Tester, sua conta' }).click()
  const dialog = page.getByRole('dialog', { name: 'Sua conta' })
  await expect(dialog.getByRole('region', { name: 'Seu jogador' })).toContainText('Pitbull')
  await expect(dialog.getByRole('link', { name: 'Ver minha página' })).toHaveAttribute('href', `/jogadores/${pitbull.id}-pitbull`)
})

test('explains an expired icon, Riot being down, and a claim without a Riot ID', async ({ page, request }) => {
  const pitbull = await rosterPlayer(request, 'Pitbull')
  const expired = { iconId: 3, expiresAt: '2026-01-01T00:00:00Z' }
  const account: Account = { player: null, requests: { ...NO_REQUESTS, claims: [claimOf(pitbull, { icon: expired })] } }
  await signIn(page, account)
  const calls: string[] = []
  await page.route('**/api/claims/41/icon', on('POST', (route) => {
    calls.push('icon')
    if (calls.length === 1) return route.fulfill({ status: 503, json: { error: 'riot_unavailable' } })
    return route.fulfill({ json: { iconId: 8, expiresAt: new Date(Date.now() + 15 * 60_000).toISOString() } })
  }))
  await page.route('**/api/claims/41/verify', on('POST', (route) => {
    calls.push('verify')
    return route.fulfill({ status: 409, json: { error: 'icon_challenge_expired' } })
  }))
  await page.route('**/api/claims/41', on('DELETE', async (route) => {
    account.requests = { ...NO_REQUESTS, claims: [claimOf(pitbull, { status: 'cancelled', decidedAt: NOW })] }
    await route.fulfill({ status: 204 })
  }))

  // A pending claim opens its flow by itself.
  await page.goto('/participar')
  const flow = page.getByRole('region', { name: 'Sou eu' })
  await expect(flow.getByText('Este ícone expirou. Mostre outro para tentar de novo.')).toBeVisible()
  await flow.getByRole('button', { name: 'Mostrar outro ícone' }).click()
  await expect(flow.getByRole('alert')).toContainText('um admin aprova')
  expect(await overflow(page)).toBe(0)

  // Retrying asks for an icon again, not to verify the expired one.
  await flow.getByRole('button', { name: 'Tentar de novo' }).click()
  await expect(flow.getByText('Escolha este ícone (nº 8) e salve.')).toBeVisible()
  expect(calls).toEqual(['icon', 'icon'])

  // The server expired it before the countdown did: the expired notice, once.
  await flow.getByRole('button', { name: 'Verificar' }).click()
  await expect(flow.getByText('Este ícone expirou. Mostre outro para tentar de novo.')).toBeVisible()
  await expect(flow.getByText(/O ícone expirou/)).toHaveCount(0)
  await expect(flow.getByRole('button', { name: 'Verificar' })).toHaveCount(0)
  expect(calls).toEqual(['icon', 'icon', 'verify'])

  // Without a Riot ID, the claim waits for an admin.
  account.requests = { ...NO_REQUESTS, claims: [claimOf({ ...pitbull, riotId: null }, { iconCheck: false })] }
  await page.reload()
  await expect(flow).toContainText(`Peça ao presidente do ${pitbull.team?.name} para registrar`)
  await expect(flow.getByRole('button', { name: 'Mostrar ícone' })).toHaveCount(0)

  await flow.getByRole('button', { name: 'Cancelar pedido' }).click()
  await expect(flow.getByRole('searchbox', { name: 'Ache seu jogador' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Meus pedidos' })).toContainText('Cancelado')
})

// A player the admin added by nickname alone: the claim brings the Riot ID,
// pending the admin with the claim.
test('asks a player without a Riot ID for theirs on the claim', async ({ page }) => {
  const vulgo = { id: 9002, nickname: 'Vulgo', riotId: null }
  await page.route('**/api/players', async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    body.players.push({ ...body.players[0], ...vulgo, linked: false, slug: 'vulgo' })
    await route.fulfill({ response, json: body })
  })
  const account: Account = { player: null, requests: NO_REQUESTS }
  await signIn(page, account)
  await page.route('**/api/claims', on('POST', async (route) => {
    expect(route.request().postDataJSON()).toEqual({ playerId: vulgo.id, riotId: 'Vulgo#BR1' })
    const claim = claimOf({ ...vulgo, team: null }, { iconCheck: false, requestedRiotId: 'Vulgo#BR1' })
    account.requests = { ...NO_REQUESTS, claims: [claim] }
    await route.fulfill({ status: 201, json: claim })
  }))

  await page.goto(`/participar?via=sou-eu&jogador=${vulgo.id}#pedido`)
  const flow = page.getByRole('region', { name: 'Sou eu' })
  await expect(flow.getByRole('heading', { name: 'Você é Vulgo?' })).toBeVisible()
  const riotId = flow.getByRole('textbox', { name: 'Seu Riot ID' })
  await expect(flow).toContainText('Vulgo ainda não tem Riot ID no site.')
  await expect(flow.getByRole('button', { name: 'Sim, sou eu' })).toBeDisabled()
  await riotId.fill('Vulgo#BR1')
  expect(await overflow(page)).toBe(0)
  await flow.getByRole('button', { name: 'Sim, sou eu' }).click()
  await expect(flow).toContainText('Pedimos ao admin para registrar seu Riot ID Vulgo#BR1.')
  await expect(flow.getByRole('button', { name: 'Mostrar ícone' })).toHaveCount(0)
})

// A claim the icon check only proves: a free agent on the board (no team
// registered the account) — the admin still approves.
test('proves a claim on a free agent with the icon and still waits for the admin', async ({ page }) => {
  const nova = { id: 9001, nickname: 'Nova', riotId: 'Nova#BR1' }
  await page.route('**/api/players', async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    body.players.push({ ...body.players[0], ...nova, team: null, freeAgent: true, linked: false, slug: 'nova' })
    await route.fulfill({ response, json: body })
  })
  const account: Account = { player: null, requests: NO_REQUESTS }
  await signIn(page, account)
  const claim = claimOf({ ...nova, team: null }, { iconLinks: false })
  await page.route('**/api/claims', on('POST', async (route) => {
    account.requests = { ...NO_REQUESTS, claims: [claim] }
    await route.fulfill({ status: 201, json: claim })
  }))
  const expiresAt = new Date(Date.now() + 15 * 60_000).toISOString()
  await page.route('**/api/claims/41/icon', on('POST', (route) => route.fulfill({ json: { iconId: 3, expiresAt } })))
  await page.route('**/api/claims/41/verify', on('POST', async (route) => {
    const proven = { ...claim, proven: true }
    account.requests = { ...NO_REQUESTS, claims: [proven] }
    await route.fulfill({ json: proven })
  }))

  await page.goto(`/participar?via=sou-eu&jogador=${nova.id}#pedido`)
  const flow = page.getByRole('region', { name: 'Sou eu' })
  await flow.getByRole('button', { name: 'Sim, sou eu' }).click()
  await expect(flow.getByRole('heading', { name: 'Prove que a conta é sua' })).toBeVisible()
  await expect(flow.getByRole('heading', { name: 'Depois, um admin aprova' })).toBeVisible()
  await flow.getByRole('button', { name: 'Mostrar ícone' }).click()
  await flow.getByRole('button', { name: 'Verificar' }).click()
  await expect(flow.getByText('Conta provada pelo ícone. Falta um admin aprovar o pedido.')).toBeVisible()
  await expect(flow.getByText('Aguardando admin')).toBeVisible()
  await expect(flow.getByText('Pronto! Você é Nova.')).toHaveCount(0)
  expect(await overflow(page)).toBe(0)
})

test('opens a flow from a player page and from the free agents tab', async ({ page, request }) => {
  const pitbull = await rosterPlayer(request, 'Pitbull')
  await signIn(page, { player: null, requests: NO_REQUESTS })

  // "Reivindicar este jogador" asks "É você?" about that player at once.
  await page.goto(`/jogadores/${pitbull.id}`)
  await page.getByRole('link', { name: 'Reivindicar este jogador' }).click()
  await expect(page).toHaveURL(new RegExp(`/participar\\?via=sou-eu&jogador=${pitbull.id}#pedido$`))
  const flow = page.getByRole('region', { name: 'Sou eu' })
  await expect(flow.getByRole('heading', { name: 'Você é Pitbull?' })).toBeFocused()
  const paths = page.getByRole('navigation', { name: 'Como você quer participar' })
  await expect(paths.getByRole('link', { name: /Sou eu/ })).toHaveAttribute('aria-current', 'true')
  expect(await overflow(page)).toBe(0)
  await flow.getByRole('button', { name: 'Escolher outro' }).click()
  await expect(flow.getByRole('searchbox', { name: 'Ache seu jogador' })).toBeFocused()

  // The free agents tab's tiles open their own flow.
  await page.goto('/jogadores?aba=free-agents')
  await page.getByRole('link', { name: /Quero jogar/ }).click()
  await expect(page).toHaveURL(/\/participar\?via=free-agent#pedido$/)
  await expect(page.getByRole('region', { name: 'Quero jogar' }).getByRole('textbox', { name: 'Nick' })).toBeVisible()
  await page.goBack()
  await page.getByRole('link', { name: /Inscrever meu time/ }).click()
  await expect(page.getByRole('region', { name: 'Inscrever meu time' }).getByRole('textbox', { name: 'Sigla' })).toBeVisible()
})

test('registers a free agent and shows the request', async ({ page }) => {
  const account: Account = { player: null, requests: NO_REQUESTS }
  await signIn(page, account)
  const registration = {
    player: { id: 9001, nickname: 'Nova', riotId: 'Nova#BR1' },
    status: 'pending',
    createdAt: NOW,
    decidedAt: null,
    iconCheck: true,
    icon: null,
    proven: false,
  }
  let sent = 0
  await page.route('**/api/free-agents', on('POST', async (route) => {
    if (sent++ === 0) return route.fulfill({ status: 422, json: { error: 'riot_id_not_found' } })
    expect(route.request().postDataJSON()).toEqual({ nickname: 'Nova', riotId: 'Nova#BR1' })
    account.requests = { ...NO_REQUESTS, freeAgent: registration }
    await route.fulfill({ status: 201, json: registration })
  }))

  await page.goto('/participar?via=free-agent')
  const flow = page.getByRole('region', { name: 'Quero jogar' })
  await flow.getByRole('textbox', { name: 'Nick' }).fill('Nova')
  const riotId = flow.getByRole('textbox', { name: 'Riot ID' })
  await riotId.fill('Nova#BR2')
  await flow.getByRole('button', { name: 'Enviar inscrição' }).click()
  await expect(riotId).toHaveAttribute('aria-invalid', 'true')
  await expect(riotId).toHaveAccessibleDescription('A Riot não achou essa conta. Confira o nome e a tag.')
  expect(await overflow(page)).toBe(0)

  await riotId.fill('Nova#BR1')
  await flow.getByRole('button', { name: 'Enviar inscrição' }).click()
  await expect(flow.getByRole('heading', { name: 'Nova' })).toBeVisible()
  await expect(flow).toContainText('Um admin vai revisar sua inscrição.')

  // The registration proves its account with the icon; the admin still decides.
  const expiresAt = new Date(Date.now() + 15 * 60_000).toISOString()
  await page.route('**/api/free-agents/icon', on('POST', (route) => route.fulfill({ json: { iconId: 9, expiresAt } })))
  await page.route('**/api/free-agents/verify', on('POST', async (route) => {
    account.requests = { ...NO_REQUESTS, freeAgent: { ...registration, proven: true } }
    await route.fulfill({ json: { ...registration, proven: true } })
  }))
  await expect(flow.getByRole('heading', { name: 'Prove que a conta é sua' })).toBeVisible()
  await flow.getByRole('button', { name: 'Mostrar ícone' }).click()
  await expect(flow.getByText('Escolha este ícone (nº 9) e salve.')).toBeVisible()
  await flow.getByRole('button', { name: 'Verificar' }).click()
  await expect(flow.getByText('Conta provada pelo ícone. Falta um admin aprovar a inscrição.')).toBeVisible()
  await expect(flow.getByText('Aguardando admin')).toBeVisible()
  const requests = page.getByRole('region', { name: 'Meus pedidos' })
  await expect(requests).toContainText('Free agent · Nova')
  await expect(requests).toContainText('Aguardando admin')
  await expect(requests).toContainText('04/12, 18:00') // NOW in São Paulo; Tokyo reads 05/12, 06:00

  // Approved, which links the user: their page and the board.
  account.player = { id: 9001, slug: 'nova', nickname: 'Nova', riotId: 'Nova#BR1' }
  account.requests = { ...NO_REQUESTS, freeAgent: { ...registration, status: 'approved', decidedAt: NOW } }
  await page.reload()
  await expect(flow.getByRole('link', { name: 'Ver minha página' })).toHaveAttribute('href', '/jogadores/9001')
  await expect(flow.getByRole('link', { name: 'Ver o quadro de free agents' })).toBeVisible()
  await expect(requests.getByRole('link', { name: 'Minha página' })).toHaveAttribute('href', '/jogadores/9001')

  // Signed by a team: off the board, so only their page.
  account.requests = { ...NO_REQUESTS, freeAgent: { ...registration, status: 'signed', decidedAt: NOW } }
  await page.reload()
  await expect(flow).toContainText('Um time te contratou.')
  await expect(flow.getByRole('link', { name: 'Ver minha página' })).toHaveAttribute('href', '/jogadores/9001')
  await expect(flow.getByRole('link', { name: 'Ver o quadro de free agents' })).toHaveCount(0)
  await expect(requests.getByRole('link', { name: 'Minha página' })).toHaveAttribute('href', '/jogadores/9001')
  expect(await overflow(page)).toBe(0)
})

test('applies with a team, checking the color live', async ({ page }) => {
  const account: Account = { player: null, requests: NO_REQUESTS }
  await signIn(page, account)
  let body: { tag: string; color: string; players: unknown[] } | undefined
  let sent = 0
  await page.route('**/api/team-applications', on('POST', async (route) => {
    body = route.request().postDataJSON()
    if (sent++ === 0) return route.fulfill({ status: 400, json: { error: 'invalid_riot_id', player: 5 } })
    if (sent === 2) return route.fulfill({ status: 400, json: { error: 'invalid_riot_id', player: 2 } })
    const application = { id: 5, ...body, status: 'pending', createdAt: NOW, decidedAt: null }
    account.requests = { ...NO_REQUESTS, teamApplications: [application] }
    await route.fulfill({ status: 201, json: application })
  }))

  await page.goto('/participar?via=time')
  const flow = page.getByRole('region', { name: 'Inscrever meu time' })
  await flow.getByRole('textbox', { name: 'Sigla' }).fill('nova')
  await expect(flow.getByRole('textbox', { name: 'Sigla' })).toHaveValue('NOVA')
  await flow.getByRole('textbox', { name: 'Nome do time' }).fill('Nova Era')

  const color = flow.getByLabel('Cor do time')
  await color.fill('#2a1a3a')
  await expect(color).toHaveAccessibleDescription(/Essa cor some no fundo escuro do site \(1,22:1; o mínimo é 3:1\)/)
  await color.fill('#777777')
  await expect(color).toHaveAccessibleDescription(/A sigla fica difícil de ler nessa cor \(4,48:1; o mínimo é 4,5:1\)/)
  await flow.getByRole('button', { name: 'Enviar inscrição do time' }).click()
  await expect(flow.getByRole('alert')).toContainText('A sigla fica difícil de ler')
  expect(body).toBeUndefined() // a failing color never leaves the page
  await color.fill('#2e6afe')
  await expect(color).toHaveAccessibleDescription(/Boa: a sigla lê bem \(4,56:1\)/)

  const rows = flow.getByRole('group', { name: /^Jogador \d+$/ })
  await expect(rows).toHaveCount(5)
  const names = ['Ana', 'Bia', 'Caio', 'Duda', 'Edu']
  for (const [i, name] of names.entries()) {
    const row = flow.getByRole('group', { name: `Jogador ${i + 1}` })
    await row.getByRole('textbox', { name: 'Nick' }).fill(name)
    await row.getByRole('textbox', { name: 'Riot ID' }).fill(`${name}#BR1`)
  }
  await expect(flow.getByRole('group', { name: 'Jogador 2' }).getByRole('combobox', { name: 'Posição' })).toHaveValue('jungle')
  await flow.getByRole('button', { name: 'Adicionar reserva' }).click()
  await flow.getByRole('button', { name: 'Adicionar reserva' }).click()
  await expect(rows).toHaveCount(7)
  await expect(flow.getByRole('group', { name: 'Jogador 6' }).getByRole('combobox', { name: 'Posição' })).toHaveValue('substitute')
  const riotIdOf = (n: number) => flow.getByRole('group', { name: `Jogador ${n}` }).getByRole('textbox', { name: 'Riot ID' })
  for (const [i, name] of ['Fifi', 'Gabi'].entries()) {
    await flow.getByRole('group', { name: `Jogador ${i + 6}` }).getByRole('textbox', { name: 'Nick' }).fill(name)
    await riotIdOf(i + 6).fill(`${name}#BR1`)
  }
  expect(await overflow(page)).toBe(0)

  // Removing the player an error is about takes the error along; it never
  // lands on the player who moves up.
  await flow.getByRole('button', { name: 'Enviar inscrição do time' }).click()
  await expect(riotIdOf(6)).toHaveAttribute('aria-invalid', 'true')
  // Any row can go, a starter too: an incomplete team may sign up.
  await expect(flow.getByRole('button', { name: 'Remover jogador 1' })).toBeVisible()
  await flow.getByRole('button', { name: 'Remover jogador 6' }).click()
  await expect(rows).toHaveCount(6)
  await expect(riotIdOf(6)).toHaveValue('Gabi#BR1')
  await expect(riotIdOf(6)).not.toHaveAttribute('aria-invalid', 'true')
  await expect(flow.getByRole('alert')).toHaveCount(0)

  await flow.getByRole('button', { name: 'Enviar inscrição do time' }).click()
  const third = flow.getByRole('group', { name: 'Jogador 3' }).getByRole('textbox', { name: 'Riot ID' })
  await expect(third).toHaveAttribute('aria-invalid', 'true')
  await expect(third).toHaveAccessibleDescription(/Use o formato Nome#TAG/)

  await third.fill('Caio#BR2')
  await flow.getByRole('button', { name: 'Enviar inscrição do time' }).click()
  await expect(flow.getByRole('heading', { name: 'Nova Era' })).toBeVisible()
  expect(body).toMatchObject({ tag: 'NOVA', color: '#2e6afe' })
  expect(body?.players).toHaveLength(6)
  await expect(flow).toContainText('Caio#BR2')
  await expect(page.getByRole('region', { name: 'Meus pedidos' })).toContainText('Time · Nova Era')
  expect(await overflow(page)).toBe(0)
})

test('sends a linked user to their page and a new one to join', async ({ page, request }) => {
  const pitbull = await rosterPlayer(request, 'Pitbull')
  const account: Account = { player: null, requests: NO_REQUESTS }
  await signIn(page, account)

  await page.goto('/')
  await page.getByRole('button', { name: 'Tester, sua conta' }).click()
  const dialog = page.getByRole('dialog', { name: 'Sua conta' })
  await expect(dialog).toContainText('Sua conta ainda não está ligada a um jogador da liga.')
  expect(await overflow(page)).toBe(0)
  await dialog.getByRole('link', { name: 'Participar da liga' }).click()
  await expect(page).toHaveURL(/\/participar$/)
  await expect(dialog).toHaveCount(0)
  await expect(page.getByText('Escolha um caminho acima para começar.')).toBeVisible()

  // Linked: the claim flow says so, and that switching goes through an
  // admin; no flow asks for a player again.
  account.player = { id: pitbull.id, slug: 'pitbull', nickname: 'Pitbull', riotId: null }
  await page.goto('/participar?via=sou-eu')
  const claim = page.getByRole('region', { name: 'Sou eu' })
  await expect(claim).toContainText('Sua conta já está ligada a Pitbull.')
  await expect(claim.getByRole('link')).toHaveAttribute('href', `/jogadores/${pitbull.id}-pitbull`)
  await expect(claim).toContainText('Para trocar de jogador, peça a um admin para desvincular sua conta.')
  await expect(claim.getByRole('searchbox')).toHaveCount(0)
  expect(await overflow(page)).toBe(0)
  await page.goto('/participar?via=free-agent')
  await expect(page.getByRole('region', { name: 'Quero jogar' })).toContainText('free agent é para quem ainda não tem jogador')
})

test('lets an unlinked free agent claim their player back or register again', async ({ page }) => {
  // An admin unlinked the user from Nova, the free agent they registered:
  // Nova stays on the board, claimable like any player of the season.
  const nova = { id: 9001, nickname: 'Nova', riotId: 'Nova#BR1' }
  await page.route('**/api/players', async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    const onBoard = { team: null, president: false, freeAgent: true, substitute: false, linked: false, slug: 'nova' }
    body.players.push({ ...body.players[0], ...nova, ...onBoard })
    await route.fulfill({ response, json: body })
  })
  const registration = { player: nova, status: 'approved', createdAt: NOW, decidedAt: NOW }
  const account: Account = { player: null, requests: { ...NO_REQUESTS, freeAgent: registration } }
  await signIn(page, account)
  await page.route('**/api/claims', on('POST', async (route) => {
    expect(route.request().postDataJSON()).toEqual({ playerId: nova.id, riotId: '' })
    const claim = { ...claimOf({ ...nova, team: null }), iconCheck: false }
    account.requests = { ...NO_REQUESTS, freeAgent: registration, claims: [claim] }
    await route.fulfill({ status: 201, json: claim })
  }))

  // Nova's page offers the claim, like any unlinked player of the season.
  await page.goto(`/jogadores/${nova.id}-nova`)
  await expect(page.getByRole('link', { name: 'Reivindicar este jogador' })).toHaveAttribute(
    'href',
    `/participar?via=sou-eu&jogador=${nova.id}#pedido`,
  )

  // The registration is no longer theirs: no page, and the form is back.
  await page.goto('/participar?via=free-agent')
  const flow = page.getByRole('region', { name: 'Quero jogar' })
  await expect(flow).toContainText('Um admin desvinculou sua conta de Nova.')
  await expect(flow.getByRole('textbox', { name: 'Nick' })).toBeVisible()
  await expect(flow).not.toContainText('Sua inscrição anterior foi recusada')
  const requests = page.getByRole('region', { name: 'Meus pedidos' })
  await expect(requests).toContainText('Free agent · Nova')
  await expect(requests.getByRole('link', { name: 'Minha página' })).toHaveCount(0)
  expect(await overflow(page)).toBe(0)

  // Claiming Nova back opens "É você?" on Nova, as a free agent.
  await flow.getByRole('link', { name: 'Reivindicar Nova de volta' }).click()
  await expect(page).toHaveURL(new RegExp(`/participar\\?via=sou-eu&jogador=${nova.id}#pedido$`))
  const claim = page.getByRole('region', { name: 'Sou eu' })
  await expect(claim.getByRole('heading', { name: 'Você é Nova?' })).toBeFocused()
  await expect(claim).toContainText('Nova#BR1 · Free agent')
  expect(await overflow(page)).toBe(0)

  // In the picker, the free agents come after the teams.
  await claim.getByRole('button', { name: 'Escolher outro' }).click()
  await claim.getByRole('searchbox', { name: 'Ache seu jogador' }).fill('nova')
  await expect(claim.getByRole('region', { name: 'Free agents' }).getByRole('button')).toHaveCount(1)
  await claim.getByRole('button', { name: /Nova/ }).click()
  await claim.getByRole('button', { name: 'Sim, sou eu' }).click()
  await expect(claim.getByRole('heading', { name: 'Pedido: você é Nova' })).toBeVisible()
  await expect(claim.getByText('Aguardando admin')).toBeVisible()
  // Still a free agent once sent: the FA tag, here and in the requests.
  await expect(claim.locator('.players-group__head .tag')).toHaveText('FA')
  await expect(claim).toContainText('Nova#BR1 · Free agent')
  await expect(requests.locator('.request').filter({ hasText: 'Sou eu · Nova' }).locator('.tag')).toHaveText('FA')
  expect(await overflow(page)).toBe(0)
})
