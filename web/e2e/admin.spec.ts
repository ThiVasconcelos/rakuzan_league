import { type APIRequestContext, expect, type Page, type Request, type Route, test } from '@playwright/test'

// The admin panel (/admin) and the president panel (/painel), on every
// project. The e2e server has no admin and no president: /api/me and the
// panel endpoints are faked here, and the faked writes are checked by the
// request they send. The season comes from the real server.

const AVATAR = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7'
const ADMIN = { user: { id: 1, discordId: '1', name: 'Admin', avatarUrl: AVATAR }, roles: ['admin'], player: null }
const HUGO = {
  user: { id: 2, discordId: '2', name: 'Hugo', avatarUrl: AVATAR },
  roles: [],
  player: { id: 21, slug: 'hugo', nickname: 'Hugo', riotId: null },
}
const AT = '2026-12-05T03:00:00Z'

interface Ids {
  teams: Record<string, { id: number; tag: string; name: string; color: string }>
  round1: number // Já Deu Gala × Mandioquinha Palha
  genVsMdp: number // round 5
  genVsAcc: number // round 1
}

// The ids of the real season the faked answers point at.
async function seasonIds(request: APIRequestContext): Promise<Ids> {
  const season = await (await request.get('/api/season')).json()
  const teams = Object.fromEntries(
    season.teams.map((t: { id: number; tag: string; name: string; color: string }) => [
      t.tag,
      { id: t.id, tag: t.tag, name: t.name, color: t.color },
    ]),
  )
  const round = (n: number) =>
    season.stages.find((s: { kind: string; number: number }) => s.kind === 'round' && s.number === n).series
  const find = (n: number, a: string, b: string) =>
    round(n).find((s: { teamA: number; teamB: number }) => s.teamA === teams[a].id && s.teamB === teams[b].id).id
  return { teams, round1: round(1)[0].id, genVsMdp: find(5, 'GEN', 'MDP'), genVsAcc: find(1, 'GEN', 'ACC') }
}

function overflow(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

// A page that moves on while a request is answered disposes the route.
const answer = (route: Route, reply: Parameters<Route['fulfill']>[0]) => route.fulfill(reply).catch(() => {})

// The writes a test made, in order: "METHOD /path" and the JSON body.
type Sent = { call: string; body: unknown }[]

function record(sent: Sent, request: Request) {
  const url = new URL(request.url())
  sent.push({ call: `${request.method()} ${url.pathname}`, body: request.postDataJSON() })
}

async function signIn(page: Page, me: object) {
  await page.route('**/api/me', (route) => answer(route, { json: me }))
}

function rosterPlayer(id: number, nickname: string, extra: object = {}) {
  return {
    id,
    nickname,
    riotId: null,
    slug: nickname.toLowerCase(),
    riotLinked: false,
    position: null,
    president: false,
    status: 'approved',
    user: null,
    proposedBy: null,
    proposedAt: null,
    pendingRiotId: null,
    ...extra,
  }
}

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

test.describe('gate', () => {
  test('asks a signed-out visitor to sign in', async ({ page }) => {
    await page.goto('/admin')
    await expect(page.getByText('Entre com o Discord para abrir o painel.')).toBeVisible()
    await expect(page.locator('main').getByRole('link', { name: 'Entrar com Discord' })).toBeVisible()
    expect(await overflow(page)).toBe(0)
  })

  test('tells a player the admin panel is not theirs', async ({ page }) => {
    await signIn(page, HUGO)
    await page.goto('/admin')
    await expect(page.getByText('Este painel é dos organizadores da liga.')).toBeVisible()
    await expect(page.getByRole('link', { name: 'Voltar ao início' })).toBeVisible()
  })

  test('tells a non-president the president panel is not theirs', async ({ page }) => {
    await signIn(page, HUGO)
    await page.route('**/api/president', (route) => answer(route, { status: 403, json: { error: 'not_president' } }))
    await page.goto('/painel')
    await expect(page.getByText(/Este painel é dos presidentes dos times/)).toBeVisible()
    expect(await overflow(page)).toBe(0)
  })
})

test('opens the panels from the account dialog', async ({ page }) => {
  await signIn(page, { ...ADMIN, presides: 3 })
  await page.goto('/')
  await page.getByRole('button', { name: 'Admin, sua conta' }).click()
  const dialog = page.getByRole('dialog', { name: 'Sua conta' })
  await expect(dialog.getByRole('link', { name: 'Painel do presidente' })).toHaveAttribute('href', '/painel')
  await dialog.getByRole('link', { name: 'Painel do admin' }).click()
  await expect(page).toHaveURL(/\/admin$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Painel do admin' })).toBeVisible()
})

test('decides the queue: approves at once, shows a refusal, links a dispute', async ({ page, request }) => {
  const ids = await seasonIds(request)
  const sent: Sent = []
  let claimDecided = false
  const queue = () => ({
    claims: claimDecided
      ? []
      : [
          {
            id: 7,
            player: { id: 4, nickname: 'Gala', riotId: 'gala#zone' },
            team: ids.teams.JDG,
            status: 'pending',
            method: null,
            iconCheck: false,
            icon: null,
            createdAt: AT,
            decidedAt: null,
            user: { id: 9, discordId: '9', name: 'Galinha' },
          },
        ],
    freeAgents: [],
    teamApplications: [],
    signings: [],
    proposals: [
      {
        ...rosterPlayer(40, 'Rookie', { riotId: 'Rookie#BR1', status: 'pending', position: 'substitute' }),
        proposedBy: { id: 2, discordId: '2', name: 'Hugo' },
        proposedAt: AT,
        team: ids.teams.GEN,
      },
    ],
    riotIds: [],
    confirmations: [
      { seriesId: ids.genVsMdp, teamId: ids.teams.GEN.id, kind: 'result', scoreA: 2, scoreB: 1, createdAt: AT },
      { seriesId: ids.genVsMdp, teamId: ids.teams.MDP.id, kind: 'result', scoreA: 1, scoreB: 2, createdAt: AT },
    ],
  })
  await signIn(page, ADMIN)
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'GET' && path === '/api/admin/queue') return answer(route, { json: queue() })
    record(sent, request)
    if (path === '/api/admin/claims/7/approve') {
      claimDecided = true
      return answer(route, { status: 204 })
    }
    return answer(route, { status: 409, json: { error: 'not_pending' } })
  })

  await page.goto('/admin')
  await expect(page.getByRole('heading', { level: 1, name: 'Painel do admin' })).toBeVisible()
  const tabs = page.getByRole('group', { name: 'Seção do painel' })
  await expect(tabs.getByRole('button', { name: /Fila/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(tabs.getByRole('button', { name: /Fila/ })).toContainText('3')
  expect(await overflow(page)).toBe(0)

  const claim = page.locator('.request').filter({ hasText: 'Galinha diz ser Gala' })
  await claim.getByRole('button', { name: 'Aprovar' }).click()
  await expect(page.locator('.notice')).toHaveText('Aprovado: Galinha diz ser Gala')
  await expect(claim).toHaveCount(0)
  await expect(tabs.getByRole('button', { name: /Fila/ })).toContainText('2')

  const proposal = page.locator('.request').filter({ hasText: 'Geralmente é Noob propõe Rookie' })
  await expect(proposal).toContainText('por Hugo')
  await proposal.getByRole('button', { name: 'Recusar' }).click()
  await expect(proposal.getByRole('alert')).toHaveText('Isso já foi decidido.')
  await expect(proposal.getByRole('button', { name: 'Aprovar' })).toBeVisible()
  expect(sent.map((s) => s.call)).toEqual([
    'POST /api/admin/claims/7/approve',
    `POST /api/admin/teams/${ids.teams.GEN.id}/players/40/reject`,
  ])

  // A dispute opens its series in the editor, the two words side by side.
  const dispute = page.locator('.request').filter({ hasText: 'Resultado de GEN × MDP' })
  await dispute.getByRole('link', { name: 'Decidir' }).click()
  await expect(page).toHaveURL(new RegExp(`aba=jogos&serie=${ids.genVsMdp}`))
  const card = page.locator(`#serie-${ids.genVsMdp}`)
  await expect(card.getByRole('button', { name: 'Fechar' })).toHaveAttribute('aria-expanded', 'true')
  await expect(card.getByText('Geralmente é Noob: 2–1')).toBeVisible()
  await expect(card.getByText('Os presidentes divergem: um admin decide.')).toBeVisible()
  await expect(card.locator('.series-edit__head')).toContainText('Presidentes divergem')
  await card.getByRole('button', { name: 'Usar' }).first().click()
  await expect(card.getByRole('button', { name: 'GEN 2, MDP 1' })).toHaveAttribute('aria-pressed', 'true')
  expect(await overflow(page)).toBe(0)
})

test('records a series: agreed time, score, walkover and double walkover', async ({ page, request }) => {
  const ids = await seasonIds(request)
  const sent: Sent = []
  await signIn(page, ADMIN)
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    if (request.method() === 'GET') {
      const path = new URL(request.url()).pathname
      if (path === '/api/admin/queue')
        return answer(route, {
          json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [] },
        })
    }
    record(sent, request)
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=jogos')
  const card = page.locator(`#serie-${ids.round1}`)
  await card.getByRole('button', { name: 'Editar' }).click()

  // Agreed time: round 1's week only, Wed 09/12 at 21:00. The picker opens
  // on the week's Saturday: games are ideally played on the weekend.
  await card.getByRole('button', { name: /Horário combinado/ }).click()
  const grid = card.getByRole('grid', { name: /dezembro/ })
  await expect(grid.getByRole('gridcell', { name: /12 de dezembro de 2026, fim de semana/ })).toBeFocused()
  await expect(grid.getByRole('gridcell', { name: /14 de dezembro/ })).toHaveAttribute('aria-disabled', 'true')
  await grid.getByRole('gridcell', { name: /\b9 de dezembro/ }).click()
  await card.getByRole('button', { name: '21:00', exact: true }).click()
  await card.getByRole('button', { name: 'Pronto' }).click()
  await card.getByRole('button', { name: 'Salvar horário' }).click()
  await expect(card.getByText('Horário salvo')).toBeVisible()

  // Only the scores of a BO3, then a walkover.
  const scores = card.getByRole('group', { name: 'Resultado', exact: true })
  await expect(scores.getByRole('button')).toHaveText(['2–0', '2–1', '1–2', '0–2'])
  await scores.getByRole('button', { name: 'JDG 2, MDP 1' }).click()
  await card.getByRole('button', { name: 'Salvar resultado' }).click()
  await expect(card.getByText('Resultado salvo')).toBeVisible()
  await card.getByRole('button', { name: 'MDP não compareceu' }).click()
  await card.getByRole('button', { name: 'Salvar resultado' }).click()
  await expect.poll(() => sent.length).toBe(3)
  // Neither team showed up: both lose.
  await card.getByRole('button', { name: 'Nenhum apareceu' }).click()
  await expect(card.getByRole('button', { name: 'Nenhum apareceu' })).toHaveAttribute('aria-pressed', 'true')
  await card.getByRole('button', { name: 'Salvar resultado' }).click()

  await expect.poll(() => sent.length).toBe(4)
  expect(sent[0].call).toBe(`PUT /api/admin/series/${ids.round1}/schedule`)
  expect(Date.parse((sent[0].body as { scheduledAt: string }).scheduledAt)).toBe(Date.parse('2026-12-10T00:00:00Z'))
  expect(sent[1]).toEqual({ call: `PUT /api/admin/series/${ids.round1}/result`, body: { scoreA: 2, scoreB: 1 } })
  expect(sent[2]).toEqual({ call: `PUT /api/admin/series/${ids.round1}/result`, body: { forfeit: ids.teams.MDP.id } })
  expect(sent[3]).toEqual({ call: `PUT /api/admin/series/${ids.round1}/result`, body: { doubleWalkover: true } })
  expect(await overflow(page)).toBe(0)
})

test('shows a walkover as a no-show, and corrects it to a played score', async ({ page, request }) => {
  const ids = await seasonIds(request)
  const sent: Sent = []
  await signIn(page, ADMIN)
  await page.route('**/api/season', async (route) => {
    const season = await (await route.fetch()).json()
    for (const stage of season.stages)
      for (const s of stage.series)
        if (s.id === ids.round1) Object.assign(s, { status: 'walkover', scoreA: 2, scoreB: 0, winnerId: s.teamA })
    return answer(route, { json: season })
  })
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    if (request.method() === 'GET')
      return answer(route, {
        json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [] },
      })
    record(sent, request)
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=jogos')
  const card = page.locator(`#serie-${ids.round1}`)
  await card.getByRole('button', { name: 'Editar' }).click()
  await expect(card.getByRole('button', { name: 'MDP não compareceu' })).toHaveAttribute('aria-pressed', 'true')
  await expect(card.getByRole('button', { name: 'JDG 2, MDP 0' })).toHaveAttribute('aria-pressed', 'false')
  await expect(card.getByRole('button', { name: 'Salvar resultado' })).toBeDisabled()

  // Played after all: the same numbers are a change.
  await card.getByRole('button', { name: 'JDG 2, MDP 0' }).click()
  await card.getByRole('button', { name: 'Salvar resultado' }).click()
  await expect(card.getByText('Resultado salvo')).toBeVisible()
  expect(sent).toEqual([{ call: `PUT /api/admin/series/${ids.round1}/result`, body: { scoreA: 2, scoreB: 0 } }])
  expect(await overflow(page)).toBe(0)
})

test('shows a double walkover as both lost: admin, president, schedule', async ({ page, request }) => {
  const ids = await seasonIds(request)
  const bothLost = 'Os dois perderam por W.O.'
  await page.route('**/api/season', async (route) => {
    const season = await (await route.fetch()).json()
    for (const stage of season.stages)
      for (const s of stage.series)
        if (s.id === ids.round1) Object.assign(s, { status: 'walkover', scoreA: 0, scoreB: 0, winnerId: null })
    return answer(route, { json: season })
  })
  await page.route('**/api/admin/**', (route) =>
    answer(route, {
      json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [] },
    }),
  )
  await page.route('**/api/president', (route) =>
    answer(route, {
      json: {
        team: { team: ids.teams.JDG, players: [rosterPlayer(21, 'Hugo', { president: true })] },
        confirmations: [],
        signings: [],
        competitionRunning: true,
      },
    }),
  )

  // The admin sees "neither showed up" picked, never one team's no-show.
  await signIn(page, ADMIN)
  await page.goto('/admin?aba=jogos')
  const card = page.locator(`#serie-${ids.round1}`)
  await expect(card.locator('.fixture__meta')).toHaveText(bothLost)
  await expect(card.locator('.series-edit__head .chip')).toHaveText(bothLost)
  await card.getByRole('button', { name: 'Editar' }).click()
  await expect(card.getByRole('button', { name: 'Nenhum apareceu' })).toHaveAttribute('aria-pressed', 'true')
  await expect(card.getByRole('button', { name: 'JDG não compareceu' })).toHaveAttribute('aria-pressed', 'false')
  await expect(card.getByRole('button', { name: 'Salvar resultado' })).toBeDisabled()
  expect(await overflow(page)).toBe(0)

  // A president reads the same, closed.
  await page.unroute('**/api/me')
  await signIn(page, HUGO)
  await page.goto('/painel')
  const mine = page.locator('.series-edit').filter({ hasText: bothLost })
  await mine.getByRole('button', { name: 'Abrir' }).click()
  await expect(mine.getByText('Resultado registrado: Nenhum apareceu. Só um admin corrige.')).toBeVisible()
  expect(await overflow(page)).toBe(0)

  // The public schedule: no winner, both sides muted.
  await page.goto('/')
  const series = page.locator('#schedule .series').first()
  await expect(series.locator('.series__meta .chip')).toHaveText(bothLost)
  await expect(series.locator('.series__team--loser')).toHaveCount(2)
  await expect(series.locator('.series__center .is-loser')).toHaveCount(2)
  expect(await overflow(page)).toBe(0)
})

test('edits a roster: president, positions, swaps, links to player pages', async ({ page, request }) => {
  const ids = await seasonIds(request)
  const sent: Sent = []
  let refuse = false
  const rosters = Object.values(ids.teams).map((team) => ({
    team,
    players:
      team.tag === 'GEN'
        ? [
            rosterPlayer(21, 'Hugo', { president: true, position: 'top' }),
            rosterPlayer(22, 'Pitbull', { riotId: 'pitbull#cat', riotLinked: true, position: 'mid' }),
            rosterPlayer(40, 'Rookie', { status: 'pending', proposedBy: { id: 2, discordId: '2', name: 'Hugo' } }),
          ]
        : [],
  }))
  await signIn(page, ADMIN)
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'GET' && path === '/api/admin/rosters') return answer(route, { json: { rosters } })
    if (request.method() === 'GET')
      return answer(route, {
        json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [] },
      })
    record(sent, request)
    if (refuse) return answer(route, { status: 400, json: { error: 'duplicate_position' } })
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=elencos')
  const gen = page.locator('#team-gen')
  await expect(gen.getByRole('heading', { level: 2 })).toContainText('Geralmente é Noob')
  await expect(gen.getByRole('link', { name: 'Pitbull' })).toHaveAttribute('href', '/jogadores/22-pitbull')
  await expect(gen.getByText('Conta encontrada')).toBeVisible()
  // A proposal waits: no page yet, approve or reject right here.
  const rookie = gen.locator('.member').filter({ hasText: 'Rookie' })
  await expect(rookie.getByRole('link')).toHaveCount(0)
  await expect(rookie.getByRole('button', { name: 'Aprovar' })).toBeVisible()

  // Hugo presides; any other approved player can be made president.
  await expect(gen.getByRole('button', { name: 'Tornar presidente: Hugo' })).toHaveCount(0)
  await expect(rookie.getByRole('button', { name: /Tornar presidente/ })).toHaveCount(0)
  await gen.getByRole('button', { name: 'Tornar presidente: Pitbull' }).click()
  await expect(gen.getByText('Pitbull é o presidente')).toBeVisible()
  expect(sent).toEqual([{ call: `PUT /api/admin/teams/${ids.teams.GEN.id}/president`, body: { playerId: 22 } }])

  const positions = `PUT /api/admin/teams/${ids.teams.GEN.id}/positions`
  const pitbull = gen.getByRole('combobox', { name: 'Posição de Pitbull' })
  const hugo = gen.getByRole('combobox', { name: 'Posição de Hugo' })
  await pitbull.selectOption('jungle')
  await expect.poll(() => sent.length).toBe(2)
  expect(sent[1]).toEqual({ call: positions, body: { positions: { 22: 'jungle' } } })
  await expect(pitbull).toHaveValue('mid') // the reloaded roster

  // Hugo's top: taking it swaps the two in one write.
  await pitbull.selectOption('top')
  await expect.poll(() => sent.length).toBe(3)
  expect(sent[2]).toEqual({ call: positions, body: { positions: { 22: 'top', 21: 'mid' } } })
  await expect(pitbull).toHaveValue('mid')
  await expect(hugo).toHaveValue('top')

  // A refused write shows the error and puts both selects back.
  refuse = true
  await pitbull.selectOption('top')
  await expect(gen.getByRole('alert')).toHaveText('Essa posição já tem titular: use Reserva.')
  await expect(pitbull).toHaveValue('mid')
  await expect(hugo).toHaveValue('top')
  expect(await overflow(page)).toBe(0)
})

test('unlinks a player from their Discord after a confirm step, on a roster or not', async ({ page, request }) => {
  const ids = await seasonIds(request)
  const sent: Sent = []
  let hugo = rosterPlayer(21, 'Hugo', { president: true, position: 'top', user: { id: 5, discordId: '5', name: 'Nelly' } })
  const rosters = () =>
    Object.values(ids.teams).map((team) => ({
      team,
      players: team.tag === 'GEN' ? [hugo, rosterPlayer(22, 'Pitbull', { position: 'mid' })] : [],
    }))
  // Mike's player is Nova, a free agent on the board: on no roster.
  const person = { discordId: '', avatarUrl: AVATAR, lastLoginAt: AT, grant: null }
  let members = [
    { ...person, id: 1, name: 'Admin', admin: 'root', player: null },
    { ...person, id: 6, name: 'Mike', player: { id: 9001, nickname: 'Nova', slug: 'nova' } as object | null },
  ]
  await signIn(page, ADMIN)
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'GET' && path === '/api/admin/rosters') return answer(route, { json: { rosters: rosters() } })
    if (request.method() === 'GET' && path === '/api/admin/admins') return answer(route, { json: { users: members } })
    if (request.method() === 'GET')
      return answer(route, {
        json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [] },
      })
    record(sent, request)
    if (path === '/api/admin/players/21/link') hugo = { ...hugo, user: null }
    else members = members.map((m) => (m.id === 6 ? { ...m, player: null } : m))
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=elencos')
  const gen = page.locator('#team-gen')
  const row = gen.locator('.member').filter({ hasText: 'Hugo' })
  await expect(row).toContainText('Discord de Nelly')
  // Only a linked player can be unlinked.
  await expect(gen.locator('.member').filter({ hasText: 'Pitbull' }).getByRole('button', { name: /Desvincular/ })).toHaveCount(0)

  // The first click only asks, saying what follows; Cancel backs out.
  const unlink = row.getByRole('button', { name: 'Desvincular Nelly de Hugo' })
  await unlink.click()
  const confirm = row.getByRole('group', { name: 'Desvincular Nelly de Hugo' })
  await expect(confirm).toContainText('Nelly poderá reivindicar outro jogador.')
  await expect(confirm).toContainText(
    'Hugo mantém todo o resto — time ou vaga de free agent, carteira da taverna, carta — e os votos de MVP de Nelly continuam valendo.',
  )
  await expect(confirm).toContainText('Hugo continua presidente: Nelly perde o painel do presidente.')
  await expect(confirm.getByRole('button', { name: 'Desvincular Nelly' })).toBeFocused()
  expect(await overflow(page)).toBe(0)
  // Cancel gives the focus back to Unlink.
  await confirm.getByRole('button', { name: 'Cancelar' }).click()
  await expect(confirm).toHaveCount(0)
  await expect(unlink).toBeFocused()
  expect(sent).toEqual([])

  // Unlink goes with the user: the focus lands on the player's name.
  await unlink.click()
  await confirm.getByRole('button', { name: 'Desvincular Nelly' }).click()
  await expect(row.getByRole('status')).toHaveText('Conta de Nelly desvinculada de Hugo')
  expect(sent).toEqual([{ call: 'DELETE /api/admin/players/21/link', body: null }])
  await expect(row).not.toContainText('Discord de Nelly')
  await expect(row.getByRole('button', { name: /Desvincular/ })).toHaveCount(0)
  await expect(row.getByRole('link', { name: 'Hugo' })).toBeFocused()
  await expect(row.getByText('Presidente', { exact: true })).toBeVisible()
  expect(await overflow(page)).toBe(0)

  // A free agent is on no roster: the Admins tab lists every linked user.
  await page.getByRole('group', { name: 'Seção do painel' }).getByRole('button', { name: 'Admins' }).click()
  await expect(page.getByRole('region', { name: /Admins atuais/ }).getByRole('button')).toHaveCount(0)
  const mike = page.getByRole('region', { name: 'Adicionar admin' }).locator('.request').filter({ hasText: 'Mike' })
  await expect(mike).toContainText('Joga como Nova')
  const unlinkMike = mike.getByRole('button', { name: 'Desvincular Mike de Nova' })
  await unlinkMike.click()
  await expect(mike).toContainText('Desvincular Mike de Nova?')
  await expect(mike).toContainText('Nova mantém todo o resto — time ou vaga de free agent')
  await expect(mike.getByRole('button', { name: 'Confirmar' })).toBeFocused()
  expect(await overflow(page)).toBe(0)
  await page.keyboard.press('Escape')
  await expect(unlinkMike).toBeFocused()
  await unlinkMike.click()
  await mike.getByRole('button', { name: 'Confirmar' }).click()
  await expect(page.getByText('Conta de Mike desvinculada de Nova')).toBeVisible()
  await expect(mike).toContainText('Sem jogador ligado')
  await expect(mike.getByRole('button', { name: /Desvincular/ })).toHaveCount(0)
  await expect(mike.getByRole('button', { name: 'Tornar Mike admin' })).toBeFocused()
  expect(sent.map((s) => s.call)).toEqual(['DELETE /api/admin/players/21/link', 'DELETE /api/admin/players/9001/link'])
  expect(await overflow(page)).toBe(0)
})

test('lets a president confirm, propose and sign', async ({ page, request }) => {
  const ids = await seasonIds(request)
  const sent: Sent = []
  const mdpTime = '2026-12-10T00:00:00Z'
  const panel = {
    team: {
      team: ids.teams.GEN,
      players: [
        rosterPlayer(21, 'Hugo', { president: true, user: { id: 2, discordId: '2', name: 'Hugo' } }),
        rosterPlayer(22, 'Pitbull', { riotId: 'pitbull#cat', riotLinked: true }),
      ],
    },
    confirmations: [{ seriesId: ids.genVsAcc, teamId: ids.teams.ACC.id, kind: 'schedule', scheduledAt: mdpTime, createdAt: AT }],
    signings: [],
    competitionRunning: true,
  }
  await signIn(page, HUGO)
  await page.route('**/api/president', (route) => answer(route, { json: panel }))
  await page.route('**/api/players', async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    body.players.push({
      id: 9001,
      slug: 'nova',
      nickname: 'Nova',
      riotId: 'Nova#BR1',
      team: null,
      president: false,
      freeAgent: true,
      linked: true,
      status: 'no_riot_account',
      position: null,
      queue: null,
      rank: null,
      stats: { kda: null, csPerMin: null, winRate: null },
      mainChampion: null,
    })
    await answer(route, { response, json: body })
  })
  await page.route('**/api/president/**', async (route) => {
    const request = route.request()
    record(sent, request)
    const path = new URL(request.url()).pathname
    if (path.endsWith('/schedule')) return answer(route, { json: { official: true } })
    if (path === '/api/president/signings')
      return answer(route, {
        status: 201,
        json: { id: 3, player: { id: 9001, nickname: 'Nova', riotId: 'Nova#BR1' }, team: ids.teams.GEN, status: 'pending', createdAt: AT, decidedAt: null },
      })
    return answer(route, { status: 201, json: rosterPlayer(41, 'Novato', { status: 'pending' }) })
  })

  await page.goto('/painel')
  await expect(page.getByRole('heading', { level: 1, name: 'Painel do presidente' })).toBeVisible()
  await expect(page.locator('.panel-head__team')).toHaveText('GENGeralmente é Noob')

  // The next series is open; ACC's time can be confirmed in one click.
  const card = page.locator('.series-edit').filter({ has: page.getByText('Acchetta: qua., 09/12, 21:00') })
  await expect(card.locator('.series-edit__head')).toContainText('ACC confirmou: falta você')
  await card.getByRole('button', { name: 'Confirmar o mesmo' }).click()
  await expect(card.getByText('Oficial: os dois presidentes confirmaram')).toBeVisible()
  // Presidents confirm played scores only: no walkover choice.
  await expect(card.getByRole('button', { name: /não compareceu/ })).toHaveCount(0)

  await page.getByRole('button', { name: 'Propor jogador' }).click()
  const form = page.getByRole('form', { name: 'Propor jogador para Geralmente é Noob' })
  await form.getByLabel('Nick').fill('Novato')
  await form.getByLabel('Riot ID').fill('Novato#BR1')
  await form.getByRole('button', { name: 'Propor' }).click()
  await expect(form.getByText('Novato proposto: um admin aprova')).toBeVisible()

  await expect(page.getByText('Com a liga em andamento, toda contratação espera um admin aprovar.')).toBeVisible()
  const nova = page.locator('.request').filter({ hasText: 'Nova#BR1' })
  await expect(nova.getByRole('link', { name: 'Nova' })).toHaveAttribute('href', '/jogadores/9001-nova')
  await nova.getByRole('button', { name: 'Contratar' }).click()
  await expect(nova.getByText('Nova: aguardando um admin')).toBeVisible()

  expect(sent).toEqual([
    { call: `PUT /api/president/series/${ids.genVsAcc}/schedule`, body: { scheduledAt: mdpTime } },
    { call: 'POST /api/president/players', body: { nickname: 'Novato', riotId: 'Novato#BR1', position: '' } },
    { call: 'POST /api/president/signings', body: { playerId: 9001 } },
  ])
  expect(await overflow(page)).toBe(0)
})

test('grants and revokes admins', async ({ page }) => {
  const sent: Sent = []
  // A user as GET /api/admin/admins lists them (web/src/admin/api.ts, Member).
  const member = (id: number, name: string, extra: object = {}): { id: number } & Record<string, unknown> => ({
    id,
    discordId: String(id),
    name,
    avatarUrl: AVATAR,
    lastLoginAt: AT,
    grant: null,
    player: null,
    ...extra,
  })
  const granted = { admin: 'granted', grant: { by: { id: 1, name: 'Admin' }, at: AT } }
  let members = [
    member(1, 'Admin', { admin: 'root' }),
    member(3, 'Koba', { ...granted, player: { id: 30, nickname: 'Koba', slug: 'koba' } }),
    member(5, 'João Bigode'),
    member(4, 'Mike', { player: { id: 31, nickname: 'Gala', slug: 'gala' } }),
  ]
  await signIn(page, ADMIN)
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'GET' && path === '/api/admin/admins') return answer(route, { json: { users: members } })
    if (request.method() === 'GET')
      return answer(route, {
        json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [] },
      })
    record(sent, request)
    const id = Number(path.split('/').pop())
    if (id === 5) return answer(route, { status: 409, json: { error: 'already_admin' } })
    members = members.map((m) =>
      m.id !== id ? m : request.method() === 'PUT' ? { ...m, ...granted } : { ...m, admin: undefined, grant: null },
    )
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=admins')
  const tabs = page.getByRole('group', { name: 'Seção do painel' })
  await expect(tabs.getByRole('button', { name: 'Admins' })).toHaveAttribute('aria-pressed', 'true')
  const current = page.getByRole('region', { name: /Admins atuais/ })
  const add = page.getByRole('region', { name: 'Adicionar admin' })

  // The root admin is only shown; a granted one can be revoked.
  const root = current.locator('.request').first()
  await expect(root).toContainText('Raiz')
  await expect(root).toContainText('Você')
  await expect(root.getByRole('button')).toHaveCount(0)
  await expect(current.locator('.request').filter({ hasText: 'Koba' })).toContainText('Feito admin por Admin')
  await expect(current.getByRole('link', { name: 'Koba' })).toHaveAttribute('href', '/jogadores/30-koba')
  expect(await overflow(page)).toBe(0)

  // Search by Discord name or player, accents ignored.
  const search = add.getByRole('searchbox', { name: 'Buscar por nome no Discord ou jogador' })
  await search.fill('joao')
  await expect(add.locator('.request')).toHaveText([/João Bigode/])
  await search.fill('gala')
  await expect(add.locator('.request')).toHaveText([/Mike/])
  await search.fill('ninguém')
  await expect(add.getByText('Ninguém corresponde a "ninguém".')).toBeVisible()
  await search.fill('')

  // Granting asks first; Esc puts the button back.
  const grantMike = add.getByRole('button', { name: 'Tornar Mike admin' })
  await grantMike.click()
  await expect(add.getByText('Tornar Mike admin? Vai poder fazer tudo o que você faz.')).toBeVisible()
  await expect(add.getByRole('button', { name: 'Confirmar' })).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(grantMike).toBeFocused()
  await grantMike.click()
  await add.getByRole('button', { name: 'Confirmar' }).click()
  await expect(page.getByText('Mike agora é admin.')).toBeVisible()
  await expect(current.locator('.request').filter({ hasText: 'Mike' })).toContainText('Feito admin por Admin')

  // A refusal says why in the panel's status line.
  await add.getByRole('button', { name: 'Tornar João Bigode admin' }).click()
  await add.getByRole('button', { name: 'Confirmar' }).click()
  await expect(page.getByRole('alert')).toHaveText('Essa pessoa já é admin.')

  // Revoking moves Koba back among the people who can be made admins.
  await current.getByRole('button', { name: 'Tirar o admin de Koba' }).click()
  await current.getByRole('button', { name: 'Confirmar' }).click()
  await expect(page.getByText('Koba não é mais admin.')).toBeVisible()
  await expect(add.getByRole('button', { name: 'Tornar Koba admin' })).toBeVisible()

  expect(sent.map((s) => s.call)).toEqual(['PUT /api/admin/admins/4', 'PUT /api/admin/admins/5', 'DELETE /api/admin/admins/3'])
  expect(await overflow(page)).toBe(0)
})
