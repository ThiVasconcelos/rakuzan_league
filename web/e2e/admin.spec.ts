import { crc32, deflateSync } from 'node:zlib'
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

// Tournament codes off, as the e2e server has them; the series tab loads it.
const TOURNAMENT_OFF = { mode: 'off', providerId: null, tournamentId: null, testTournamentId: null, codes: [] }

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
    imageUrl: null,
    grade: null,
    balance: 500,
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
    releases: [],
    trades: [],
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
      if (path === '/api/admin/tournament') return answer(route, { json: TOURNAMENT_OFF })
      if (path === '/api/admin/queue')
        return answer(route, {
          json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] },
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
        json: request.url().endsWith('/tournament')
          ? TOURNAMENT_OFF
          : { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] },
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
      json: route.request().url().endsWith('/tournament')
        ? TOURNAMENT_OFF
        : { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] },
    }),
  )
  await page.route('**/api/president', (route) =>
    answer(route, {
      json: {
        team: { team: ids.teams.JDG, players: [rosterPlayer(21, 'Hugo', { president: true })] },
        confirmations: [],
        signings: [],
        releases: [],
        trades: [],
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
        json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] },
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
        json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] },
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
  await expect(page.getByRole('region', { name: /Admins atuais/ }).getByRole('button')).toHaveText(['Vincular a jogador']) // the root admin, unlinked: no revoke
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
    releases: [] as object[],
    trades: [] as object[],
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
    if (path === '/api/president/releases') {
      panel.releases = [{ id: 5, player: { id: 22, nickname: 'Pitbull', riotId: 'pitbull#cat' }, team: ids.teams.GEN, status: 'pending', createdAt: AT, decidedAt: null }]
      return answer(route, { status: 201, json: panel.releases[0] })
    }
    if (path === '/api/president/trades') {
      const body = request.postDataJSON()
      panel.trades = [{
        id: 8, from: ids.teams.GEN, to: ids.teams.JDG, offered: { id: 22, nickname: 'Pitbull', riotId: 'pitbull#cat' },
        wanted: { id: body.forPlayerId, nickname: 'Gala', riotId: 'gala#zone' }, status: 'pending', krakens: body.krakens, createdAt: AT, answeredAt: null, decidedAt: null,
      }]
      return answer(route, { status: 201, json: panel.trades[0] })
    }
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

  // A release: asked in place, then pending the admin with a cancel.
  const pitbull = page.locator('.member').filter({ hasText: 'Pitbull' })
  await pitbull.getByRole('button', { name: 'Pedir saída' }).click()
  await pitbull.getByRole('button', { name: 'Pedir a saída de Pitbull' }).click()
  await expect(pitbull.getByText('Saída pedida')).toBeVisible()
  await expect(pitbull.getByRole('button', { name: 'Cancelar pedido' })).toBeVisible()

  // A trade offer: one of ours, a team, one of theirs (from the real players list).
  const gala = (await (await request.get('/api/players')).json()).players.find((p: { nickname: string }) => p.nickname === 'Gala')
  const offer = page.getByRole('form', { name: 'Nova oferta' })
  await expect(offer.getByRole('button', { name: 'Enviar oferta' })).toBeDisabled()
  await offer.getByLabel('Seu jogador').selectOption({ label: 'Pitbull' })
  await offer.getByLabel('Time', { exact: true }).selectOption({ label: 'Já Deu Gala' })
  await offer.getByLabel('Jogador deles').selectOption({ label: 'Gala' })
  await offer.getByLabel('Krakens (opcional)').fill('50') // on top, from the president's wallet (2026-12-09)
  await offer.getByRole('button', { name: 'Enviar oferta' }).click()
  await expect(page.getByText('Oferta enviada: Pitbull por Gala')).toBeVisible()
  const trade = page.locator('.request').filter({ hasText: 'Você ofereceu Pitbull pelo Gala (Já Deu Gala)' })
  await expect(trade).toContainText('Aguardando o outro presidente')
  await expect(trade).toContainText('+ 50 Krakens')
  await expect(trade.getByRole('button', { name: 'Cancelar oferta' })).toBeVisible()

  expect(sent).toEqual([
    { call: `PUT /api/president/series/${ids.genVsAcc}/schedule`, body: { scheduledAt: mdpTime } },
    { call: 'POST /api/president/players', body: { nickname: 'Novato', riotId: 'Novato#BR1', position: '' } },
    { call: 'POST /api/president/signings', body: { playerId: 9001 } },
    { call: 'POST /api/president/releases', body: { playerId: 22 } },
    { call: 'POST /api/president/trades', body: { playerId: 22, toTeamId: ids.teams.JDG.id, forPlayerId: gala.id, krakens: 50 } },
  ])
  expect(await overflow(page)).toBe(0)
})

// A w×h RGB PNG, each pixel color(x, y): a tiny generated team image.
function makePng(w: number, h: number, color: (x: number, y: number) => number[]): Buffer {
  const chunk = (type: string, data: Buffer) => {
    const body = Buffer.concat([Buffer.from(type, 'latin1'), data])
    const out = Buffer.alloc(body.length + 8)
    out.writeUInt32BE(data.length, 0)
    body.copy(out, 4)
    out.writeUInt32BE(crc32(body), body.length + 4)
    return out
  }
  const header = Buffer.alloc(13)
  header.writeUInt32BE(w, 0)
  header.writeUInt32BE(h, 4)
  header.set([8, 2], 8) // 8 bits, RGB
  const row = 1 + 3 * w // a filter byte, then the pixels
  const pixels = Buffer.alloc(h * row)
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) pixels.set(color(x, y), y * row + 1 + 3 * x)
  const signature = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
  return Buffer.concat([signature, chunk('IHDR', header), chunk('IDAT', deflateSync(pixels)), chunk('IEND', Buffer.alloc(0))])
}

test("uploads a player's card image framed in 4:3, and removes it", async ({ page, request, browserName }) => {
  const ids = await seasonIds(request)
  const sent: { call: string; type?: string; size: number }[] = []
  let image = false // what the faked server keeps
  const koba = () => rosterPlayer(21, 'Koba', { riotId: 'koba#br1', imageUrl: image ? '/api/players/21/image?v=e2e' : null })
  const rosters = () => Object.values(ids.teams).map((team) => ({ team, players: team.tag === 'GEN' ? [koba()] : [] }))
  await signIn(page, ADMIN)
  await page.route('**/api/players/21/image*', (route) => answer(route, { body: makePng(640, 480, () => [30, 60, 220]), contentType: 'image/png' }))
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'GET' && path === '/api/admin/rosters') return answer(route, { json: { rosters: rosters() } })
    if (request.method() === 'GET')
      return answer(route, {
        json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] },
      })
    sent.push({ call: `${request.method()} ${path}`, type: request.headers()['content-type'], size: request.postDataBuffer()?.length ?? 0 })
    image = request.method() === 'PUT'
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=elencos')
  const row = page.locator('.member').filter({ hasText: 'Koba' })
  const controls = row.locator('.card-image')
  await expect(controls.getByRole('button', { name: 'Enviar imagem da carta de Koba' })).toHaveText('Imagem da carta')
  await expect(controls.getByRole('button', { name: 'Remover a imagem da carta de Koba' })).toHaveCount(0)

  // Pick a wide file: the preview opens at 100% and the slider goes down to the whole image.
  const chooser = page.waitForEvent('filechooser')
  await controls.getByRole('button', { name: 'Enviar imagem da carta de Koba' }).click()
  await (await chooser).setFiles({ name: 'koba.png', mimeType: 'image/png', buffer: makePng(800, 300, () => [220, 30, 30]) })
  const form = row.getByRole('group', { name: 'Prévia da nova imagem da carta de Koba' })
  await expect(form.getByRole('img', { name: 'Prévia da nova imagem da carta de Koba' })).toBeVisible()
  const zoom = form.getByRole('slider', { name: 'Zoom' })
  await expect(zoom).toHaveValue('100')
  await expect(zoom).toHaveAttribute('min', '50') // 800×300 in 640×480: fits at half the cover scale
  await expect(form.getByRole('button', { name: 'Salvar imagem' })).toBeFocused()
  expect(await overflow(page)).toBe(0)
  await form.getByRole('button', { name: 'Salvar imagem' }).click()
  await expect(row.getByText('Imagem da carta de Koba salva')).toBeVisible()
  await expect(controls.getByRole('button', { name: 'Enviar imagem da carta de Koba' })).toHaveText('Trocar imagem da carta')

  // Removing: a confirm step with the current image.
  await controls.getByRole('button', { name: 'Remover a imagem da carta de Koba' }).click()
  const removal = row.getByRole('group', { name: 'Remover a imagem da carta de Koba' })
  await expect(removal.getByRole('img', { name: 'Imagem atual da carta de Koba' })).toBeVisible()
  await removal.getByRole('button', { name: 'Remover imagem' }).click()
  await expect(row.getByText('Imagem da carta de Koba removida')).toBeVisible()
  await expect(controls.getByRole('button', { name: 'Enviar imagem da carta de Koba' })).toHaveText('Imagem da carta')

  expect(sent.map((s) => s.call)).toEqual(['PUT /api/admin/players/21/image', 'DELETE /api/admin/players/21/image'])
  expect(sent[0].type).toBe('image/png')
  if (browserName !== 'webkit') expect(sent[0].size).toBeGreaterThan(0) // WebKit hands no Blob body to a route
})

test('uploads a team image framed by its zoom, shows it in the tags, and removes it', async ({ page, request, browserName }) => {
  const ids = await seasonIds(request)
  const gen = ids.teams.GEN
  const sent: { call: string; type?: string; body: Buffer | null }[] = []
  let logo: Buffer | null = null // what the faked server keeps
  let refuse = false
  const red = [220, 30, 30]
  const blue = [30, 60, 220]
  const rosters = Object.values(ids.teams).map((team) => ({ team, players: [] }))
  const isLogo = (url: URL) => url.pathname === `/api/teams/${gen.id}/logo`
  await signIn(page, ADMIN)
  // The season is the real one, with GEN's image as the faked server keeps it.
  await page.route('**/api/season', async (route) => {
    const response = await route.fetch()
    const season = await response.json()
    for (const team of season.teams)
      team.logoUrl = team.id === gen.id && logo ? `/api/teams/${gen.id}/logo?v=e2e${sent.length}` : null
    return answer(route, { response, json: season })
  })
  await page.route(isLogo, (route) => answer(route, logo ? { body: logo, contentType: 'image/png' } : { status: 404 }))
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'GET' && path === '/api/admin/rosters') return answer(route, { json: { rosters } })
    if (request.method() === 'GET')
      return answer(route, {
        json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] },
      })
    sent.push({ call: `${request.method()} ${path}`, type: request.headers()['content-type'], body: request.postDataBuffer() })
    if (refuse) return answer(route, { status: 400, json: { error: 'invalid_image' } })
    // WebKit sends the PNG but hands no Blob body to a route (Playwright): the
    // faked server keeps a stand-in there, and Chromium checks the bytes.
    logo = request.method() === 'PUT' ? (request.postDataBuffer() ?? makePng(256, 256, () => blue)) : null
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=times')
  const section = page.locator('.teams-edit__team').filter({ has: page.getByText('Geralmente é Noob', { exact: true }) })
  const head = section.locator('.teams-edit__head')
  await expect(head).toContainText('Geralmente é Noob')
  await expect(head.locator('.tag')).toHaveText('GEN')
  await expect(section.getByRole('button', { name: 'Remover a imagem de Geralmente é Noob' })).toHaveCount(0)
  const upload = section.getByRole('button', { name: 'Enviar imagem de Geralmente é Noob' })
  const controls = section.locator('.team-logo') // its status: the roster's own sits below
  const pick = async (file: { name: string; mimeType: string; buffer: Buffer }) => {
    const chooser = page.waitForEvent('filechooser')
    await upload.click()
    await (await chooser).setFiles(file)
  }

  // A file that is no image never leaves the browser.
  await pick({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('GEN') })
  await expect(controls.getByRole('alert')).toHaveText('Não deu para usar essa imagem: envie um PNG, JPEG ou WebP.')

  // A wide image: red bands around a blue square. At 100% the square fills
  // the preview; zoomed out to fit, the bands show, clear above and below.
  await pick({ name: 'gen.png', mimeType: 'image/png', buffer: makePng(30, 10, (x) => (x >= 10 && x < 20 ? blue : red)) })
  const form = section.getByRole('group', { name: 'Prévia da nova imagem de Geralmente é Noob' })
  const preview = form.getByRole('img', { name: 'Prévia da nova imagem de Geralmente é Noob' })
  await expect(preview).toBeVisible()
  await expect(form).toContainText('Ainda não foi salva.')
  const save = form.getByRole('button', { name: 'Salvar imagem' })
  await expect(save).toBeFocused()
  const zoom = form.getByRole('slider', { name: 'Zoom' })
  await expect(zoom).toHaveValue('100')
  await expect(zoom).toHaveAttribute('aria-valuetext', '100%')
  await expect(form.locator('output')).toHaveText('100%')
  type Rgba = number[]
  const blueish = ([r, , b]: Rgba) => b - r > 120
  const reddish = ([r, , b]: Rgba) => r - b > 120
  const pixels = () =>
    preview.evaluate((canvas: HTMLCanvasElement) => {
      const context = canvas.getContext('2d')!
      const at = (x: number, y: number) => Array.from(context.getImageData(x, y, 1, 1).data)
      return { width: canvas.width, height: canvas.height, center: at(128, 128), edge: at(24, 128), top: at(128, 8), radius: getComputedStyle(canvas).borderRadius }
    })
  const covered = await pixels()
  expect(covered).toMatchObject({ width: 256, height: 256, radius: '50%' })
  expect([covered.center, covered.edge, covered.top].map(blueish)).toEqual([true, true, true])
  expect(await overflow(page)).toBe(0)
  // Home goes to the least zoom: the whole 30 × 10 file, 34% (a third, up).
  await zoom.press('Home')
  await expect(zoom).toHaveValue('34')
  await expect(form.locator('output')).toHaveText('34%')
  await expect
    .poll(async () => {
      const fit = await pixels()
      return [blueish(fit.center), reddish(fit.edge), fit.top[3]]
    })
    .toEqual([true, true, 0])
  expect(await overflow(page)).toBe(0)

  // A refusal keeps the preview; then it goes up as a 256×256 PNG.
  refuse = true
  await save.click()
  await expect(form.getByRole('alert')).toHaveText('Não deu para usar essa imagem: envie um PNG, JPEG ou WebP.')
  refuse = false
  await save.click()
  await expect(controls.getByRole('status')).toHaveText('Imagem salva')
  await expect(form).toHaveCount(0)
  await expect(upload).toBeFocused()
  expect(sent.map((s) => `${s.call} ${s.type}`)).toEqual([
    `PUT /api/admin/teams/${gen.id}/logo image/png`,
    `PUT /api/admin/teams/${gen.id}/logo image/png`,
  ])
  const png = sent[1].body
  if (browserName !== 'webkit')
    expect([png?.subarray(1, 4).toString('latin1'), png?.readUInt32BE(16), png?.readUInt32BE(20)]).toEqual(['PNG', 256, 256])

  // Every tag from the default size up shows it, named by the team.
  const headLogo = head.getByRole('img', { includeHidden: true })
  await expect(headLogo).toHaveAttribute('alt', 'Geralmente é Noob')
  await expect(headLogo).toHaveAttribute('src', new RegExp(`^/api/teams/${gen.id}/logo\\?v=`))
  await expect.poll(() => headLogo.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(256)
  // What went up is the preview as it was: zoomed out, clear above the bands.
  if (browserName !== 'webkit') {
    const kept = await headLogo.evaluate((img: HTMLImageElement) => {
      const canvas = document.createElement('canvas')
      canvas.width = canvas.height = 256
      const context = canvas.getContext('2d')!
      context.drawImage(img, 0, 0)
      return [context.getImageData(128, 8, 1, 1).data[3], Array.from(context.getImageData(24, 128, 1, 1).data)] as const
    })
    expect([kept[0], reddish(kept[1])]).toEqual([0, true])
  }
  await expect(head.locator('.tag__letters')).toBeHidden()
  expect(await overflow(page)).toBe(0)
  // The Rosters tab's team links show it too; then back to the team's card.
  await page.goto('/admin?aba=elencos')
  await expect(page.getByRole('navigation', { name: 'Ir para o time' }).locator('img')).toHaveCount(1)
  await page.goto('/admin?aba=times')

  // Remove asks first, saying what follows; then the letters are back.
  await section.getByRole('button', { name: 'Remover a imagem de Geralmente é Noob' }).click()
  const confirm = section.getByRole('group', { name: 'Remover a imagem de Geralmente é Noob' })
  await expect(confirm.getByRole('img', { name: 'Imagem atual de Geralmente é Noob' })).toBeVisible()
  await expect(confirm).toContainText('Remover a imagem de Geralmente é Noob? As tags voltam a mostrar as letras.')
  await expect(confirm).not.toContainText('Imagem salva') // the last step's outcome stays behind
  await expect(confirm.getByRole('button', { name: 'Remover imagem' })).toBeFocused()
  expect(await overflow(page)).toBe(0)
  await confirm.getByRole('button', { name: 'Cancelar' }).click()
  await expect(section.getByRole('button', { name: 'Remover a imagem de Geralmente é Noob' })).toBeFocused()
  await section.getByRole('button', { name: 'Remover a imagem de Geralmente é Noob' }).click()
  await confirm.getByRole('button', { name: 'Remover imagem' }).click()
  await expect(controls.getByRole('status')).toHaveText('Imagem removida')
  expect(sent.at(-1)).toMatchObject({ call: `DELETE /api/admin/teams/${gen.id}/logo` })
  await expect(head.locator('.tag')).toHaveText('GEN')
  await expect(head.locator('img')).toHaveCount(0)
  await expect(upload).toBeFocused()
})

test('shows a team image in the large tags and the letters in the small ones', async ({ page, request }) => {
  const ids = await seasonIds(request)
  const gen = ids.teams.GEN
  const logo = makePng(4, 4, () => [30, 60, 220])
  await page.route('**/api/season', async (route) => {
    const response = await route.fetch()
    const season = await response.json()
    for (const team of season.teams) team.logoUrl = team.id === gen.id ? `/api/teams/${gen.id}/logo?v=e2e` : null
    return answer(route, { response, json: season })
  })
  await page.route(
    (url) => url.pathname === `/api/teams/${gen.id}/logo`,
    (route) => answer(route, { body: logo, contentType: 'image/png' }),
  )

  await page.goto('/')
  const standings = page.getByRole('table', { name: 'Classificação da fase de pontos' })
  const tag = standings.getByRole('img', { includeHidden: true })
  await expect(tag).toHaveCount(1)
  await expect(tag).toBeVisible()
  await expect(tag).toHaveAttribute('alt', 'Geralmente é Noob')
  expect((await tag.boundingBox())?.width).toBe(36)
  // The image never leaves the circle: the same box as its tag, on every engine.
  expect(await tag.boundingBox()).toEqual(await standings.locator('.tag--logo').first().boundingBox())
  // The small tags of the fixtures keep the letters.
  const small = page.locator('.fixture .tag--logo')
  await expect(small.first()).toBeAttached()
  await expect(small.first().locator('img')).toBeHidden()
  await expect(small.first().locator('.tag__letters')).toBeVisible()
  expect(await overflow(page)).toBe(0)

  // The players page: its quick link and group head, then a GEN player's
  // card, from the list and from the player's own page.
  type Tagged = { id: number; logoUrl?: string } | null
  const mark = (team: Tagged) => {
    if (team?.id === gen.id) team.logoUrl = `/api/teams/${gen.id}/logo?v=e2e`
  }
  await page.route(
    (url) => /^\/api\/players(\/\d+)?$/.test(url.pathname),
    async (route) => {
      const response = await route.fetch()
      const body = await response.json()
      body.teams?.forEach(mark)
      body.players?.forEach((p: { team: Tagged }) => mark(p.team))
      if (body.card) mark(body.card.player.team)
      return answer(route, { response, json: body })
    },
  )
  await page.goto('/jogadores')
  const jump = page.getByRole('navigation', { name: 'Ir para o time' }).getByRole('img', { includeHidden: true })
  await expect(jump).toHaveCount(1)
  await expect(jump).toBeVisible()
  await expect(page.locator('#gen .players-group__head img')).toBeVisible()
  expect(await overflow(page)).toBe(0)
  await page.locator('#gen').getByRole('link', { name: /Pitbull/i }).click()
  const cardLogo = page.getByRole('article', { name: 'Pitbull' }).locator('.player-card__team img')
  await expect(cardLogo).toBeVisible()
  await page.reload()
  await expect(cardLogo).toBeVisible()
  await expect(page.getByRole('article', { name: 'Pitbull' })).toContainText('Geralmente é Noob') // sr-only name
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
        json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] },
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
  await expect(root.getByRole('button')).toHaveText(['Vincular a jogador']) // never a revoke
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

  // Linking someone to a player with no claim: a picker of the season's
  // unclaimed players; Confirm waits for a choice.
  const bigode = add.locator('.request').filter({ hasText: 'João Bigode' })
  await bigode.getByRole('button', { name: 'Cancelar' }).click() // the refused grant's question is still open
  await bigode.getByRole('button', { name: 'Vincular João Bigode a um jogador' }).click()
  await expect(bigode.getByText('Vincular João Bigode a qual jogador?')).toBeVisible()
  const confirmLink = bigode.getByRole('button', { name: 'Confirmar' })
  await expect(confirmLink).toBeDisabled()
  const picker = bigode.getByRole('combobox', { name: 'Jogador' })
  await picker.selectOption({ label: 'Hugo · GEN' })
  const hugoId = Number(await picker.inputValue())
  await confirmLink.click()
  await expect(page.getByText('João Bigode vinculado a Hugo.')).toBeVisible()
  expect(sent.at(-1)).toEqual({ call: `PUT /api/admin/players/${hugoId}/link`, body: { userId: 5 } })

  expect(sent.map((s) => s.call)).toEqual([
    'PUT /api/admin/admins/4',
    'PUT /api/admin/admins/5',
    'DELETE /api/admin/admins/3',
    `PUT /api/admin/players/${hugoId}/link`,
  ])
  expect(await overflow(page)).toBe(0)
})

test("changes a round's pairings: live checks, the repeat warning, then saves", async ({ page, request }) => {
  const ids = await seasonIds(request)
  const season = await (await request.get('/api/season')).json()
  const round1: { id: number }[] = season.stages[0].series
  const sent: Sent = []
  let seasonLoads = 0
  // stale: the season as loaded before another admin gave other rounds
  // JDG × KONO and MKOI × MDP.
  let stale = false
  const matchup = (a: number, b: number) => [Math.min(a, b), Math.max(a, b)].join()
  const taken = [matchup(ids.teams.JDG.id, ids.teams.KONO.id), matchup(ids.teams.MKOI.id, ids.teams.MDP.id)]
  await signIn(page, ADMIN)
  await page.route('**/api/season', async (route) => {
    seasonLoads += 1
    const strip = stale // as the request left
    const response = await route.fetch()
    if (!strip) return answer(route, { response })
    const json = await response.json()
    json.stages = json.stages.map((st: { series: { teamA: number; teamB: number }[] }, i: number) =>
      i === 0 ? st : { ...st, series: st.series.filter((s) => !taken.includes(matchup(s.teamA, s.teamB))) },
    )
    return answer(route, { response, json })
  })
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    if (request.method() === 'GET')
      return answer(route, {
        json: request.url().endsWith('/tournament')
          ? TOURNAMENT_OFF
          : { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] },
      })
    record(sent, request)
    if (request.postDataJSON()?.confirmRepeat === false)
      return answer(route, { status: 409, json: { error: 'repeated_matchup', repeats: [] } })
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=jogos')
  // Playoff sides come from the standings: no editor there.
  await expect(page.getByRole('region', { name: /^Semifinal/ }).getByRole('button', { name: 'Editar confrontos' })).toHaveCount(0)
  const stage = page.getByRole('region', { name: /^Rodada 1\b/ })
  const toggle = stage.getByRole('button', { name: 'Editar confrontos' })
  await toggle.click()
  await expect(stage.getByRole('button', { name: 'Fechar confrontos' })).toHaveAttribute('aria-expanded', 'true')
  const form = stage.getByRole('form', { name: 'Confrontos da Rodada 1' })
  const save = form.getByRole('button', { name: 'Salvar confrontos' })
  await expect(save).toBeDisabled()

  // KONO against JDG while it still plays MKOI: the round breaks, live.
  await form.getByRole('combobox', { name: 'Série 1: segundo time' }).selectOption(String(ids.teams.KONO.id))
  await expect(form.getByRole('alert')).toHaveText('KONO está em mais de uma série.')
  await expect(form.getByText('Era JDG × MDP')).toBeVisible()
  await expect(save).toBeDisabled()
  // A team against itself.
  await form.getByRole('combobox', { name: 'Série 2: segundo time' }).selectOption(String(ids.teams.MKOI.id))
  await expect(form.getByRole('alert')).toContainText('Série 2: MKOI contra ele mesmo.')

  // MDP takes KONO's place: every team plays once, but both matchups are
  // other rounds' already.
  await form.getByRole('combobox', { name: 'Série 2: segundo time' }).selectOption(String(ids.teams.MDP.id))
  await expect(form.getByRole('alert')).toHaveCount(0)
  await expect(form.getByText('JDG × KONO já é jogo da Rodada 2.')).toBeVisible()
  await expect(form.getByText('MKOI × MDP já é jogo da Rodada 3.')).toBeVisible()
  stale = true // the reload after the save misses what another admin does next
  await form.getByRole('button', { name: 'Salvar mesmo assim' }).click()

  await expect(form).toHaveCount(0)
  await expect(stage.getByText('Confrontos salvos')).toBeVisible()
  await expect(toggle).toBeFocused()
  await expect.poll(() => seasonLoads).toBeGreaterThan(1) // the series list reloaded
  expect(sent).toEqual([
    {
      call: `PUT /api/admin/stages/${season.stages[0].id}/pairings`,
      body: {
        series: [
          { id: round1[0].id, teamA: ids.teams.JDG.id, teamB: ids.teams.KONO.id },
          { id: round1[1].id, teamA: ids.teams.MKOI.id, teamB: ids.teams.MDP.id },
          { id: round1[2].id, teamA: ids.teams.GEN.id, teamB: ids.teams.ACC.id },
        ],
        confirmRepeat: true,
      },
    },
  ])
  expect(await overflow(page)).toBe(0)

  // The same change on a season loaded before another admin gave other
  // rounds those matchups: no warning, so Save sends no confirm. The
  // refusal reloads the season, the warning shows, and Save confirms.
  stale = false
  await toggle.click()
  await form.getByRole('combobox', { name: 'Série 1: segundo time' }).selectOption(String(ids.teams.KONO.id))
  await form.getByRole('combobox', { name: 'Série 2: segundo time' }).selectOption(String(ids.teams.MDP.id))
  await expect(form.getByText('JDG × KONO já é jogo da Rodada 2.')).toHaveCount(0)
  await save.click()
  await expect(form.getByRole('alert')).toHaveText('Outra rodada já tem esse confronto. Confira o aviso e salve de novo.')
  await expect(form.getByText('JDG × KONO já é jogo da Rodada 2.')).toBeVisible()
  await form.getByRole('button', { name: 'Salvar mesmo assim' }).click()
  await expect(form).toHaveCount(0)
  expect(sent.slice(1).map((s) => (s.body as { confirmRepeat: boolean }).confirmRepeat)).toEqual([false, true])
  expect(await overflow(page)).toBe(0)
})

// Tournament codes and test games (design-manual → Panels, Tournament
// codes, Test game; docs/riot_data.md, Tournament codes). The e2e server
// runs with codes off and no Riot key, so the tournament endpoints are
// faked here in stub mode.

const EMPTY_QUEUE = { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] }

// A stored code, with the games its lobby played.
function code(value: string, where: { seriesId?: number; game?: number; testGameId?: number }, games: object[] = []) {
  return {
    code: value,
    mode: 'stub',
    seriesId: where.seriesId ?? null,
    game: where.game ?? null,
    testGameId: where.testGameId ?? null,
    createdAt: AT,
    callbackAt: null,
    checkedAt: null,
    games,
    superseded: false,
  }
}

// The clipboard is the browser's to grant: WebKit refuses, and the page
// then selects the code instead.
async function allowClipboard(page: Page) {
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => {})
}

test("generates a series' tournament codes, copies one and takes the codes' score as the result draft", async ({ page, request }) => {
  const ids = await seasonIds(request)
  const sent: Sent = []
  const played = (matchId: string, winnerTeamId: number) => ({ matchId, playedAt: AT, complete: true, winnerTeamId, attachedAt: null, game: null })
  const codes = [code('STUB-A1', { seriesId: ids.round1, game: 1 }, [played('BR1_1001', ids.teams.JDG.id), played('BR1_1002', ids.teams.JDG.id)])]
  await signIn(page, ADMIN)
  await allowClipboard(page)
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'GET') {
      if (path === '/api/admin/tournament')
        return answer(route, { json: { mode: 'stub', providerId: 1, tournamentId: 2, testTournamentId: 2, codes } })
      return answer(route, { json: EMPTY_QUEUE })
    }
    record(sent, request)
    if (path.endsWith('/games/2/code')) {
      // The first code is made; Riot refuses the accounts for another.
      if (codes.some((c) => c.game === 2)) return answer(route, { status: 409, json: { error: 'accounts_rejected' } })
      const made = code('STUB-B2', { seriesId: ids.round1, game: 2 })
      codes.unshift(made)
      return answer(route, {
        status: 201,
        json: { code: made, missing: [{ playerId: 99, nickname: 'Rookie', riotId: null, teamId: ids.teams.JDG.id }] },
      })
    }
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=jogos')
  const banner = page.getByRole('group', { name: 'Códigos de torneio' }).first()
  await expect(banner).toContainText('Códigos de teste da Riot')
  const card = page.locator(`#serie-${ids.round1}`)
  await card.getByRole('button', { name: 'Editar' }).click()
  const part = card.getByRole('group', { name: 'Códigos de torneio' })

  // Game 1 has a code; game 2 gets one, with who cannot get in.
  const game1 = part.getByRole('group', { name: 'Jogo 1' })
  await expect(game1.locator('code')).toHaveText('STUB-A1')
  await expect(game1.getByRole('button', { name: 'Gerar outro código do Jogo 1' })).toBeVisible()
  await expect(game1).toContainText('2 partidas jogadas')
  const game2 = part.getByRole('group', { name: 'Jogo 2' })
  await expect(game2).toContainText('Sem código ainda.')
  await game2.getByRole('button', { name: 'Gerar código do Jogo 2' }).click()
  await expect(game2.getByRole('status').filter({ hasText: 'Código do jogo 2 gerado' })).toBeVisible()
  await expect(game2.locator('code')).toHaveText('STUB-B2')
  await expect(game2.getByText(/Sem conta da Riot vinculada: Rookie/)).toBeVisible()
  await expect(game2).toContainText('Aguardando uma partida')

  // Another code for game 2, refused by Riot: the reason under that row, the code kept.
  await game2.getByRole('button', { name: 'Gerar outro código do Jogo 2' }).click()
  await expect(game2.getByRole('alert')).toContainText('A Riot recusou as contas dos jogadores')
  await expect(game1.getByRole('alert')).toHaveCount(0)
  await expect(game2.locator('code')).toHaveText('STUB-B2')
  expect(sent).toEqual([
    { call: `POST /api/admin/series/${ids.round1}/games/2/code`, body: {} },
    { call: `POST /api/admin/series/${ids.round1}/games/2/code`, body: {} },
  ])

  // Copy: the clipboard, or the code selected.
  await game1.getByRole('button', { name: 'Copiar o código do Jogo 1' }).click()
  await expect(game1.getByRole('status').filter({ hasText: /Copiado|Selecionado: copie/ })).toBeVisible()

  // The games the codes played, and their score as the result's draft.
  const playedList = part.locator('.codes__played')
  await expect(playedList.getByRole('listitem')).toHaveCount(2)
  await expect(playedList.getByText('Não anexada')).toHaveCount(2)
  await expect(playedList).toContainText('Já Deu Gala venceu')
  await expect(part).toContainText('Pelos códigos: JDG 2–0 MDP')
  await part.getByRole('button', { name: 'Usar no resultado' }).click()
  await expect(card.getByRole('button', { name: 'JDG 2, MDP 0' })).toHaveAttribute('aria-pressed', 'true')
  await expect(part).toContainText('Confira e salve o resultado.')
  await expect(card.getByRole('button', { name: 'Salvar resultado' })).toBeEnabled()
  expect(await overflow(page)).toBe(0)
})

test('runs a test game: sides, a code, a read match and its box score, then deletes it', async ({ page, request }) => {
  const season = await (await request.get('/api/season')).json()
  const jdg = season.teams.find((t: { tag: string }) => t.tag === 'JDG')
  const player: { playerId: number; nickname: string } = jdg.roster[0]
  const sent: Sent = []
  const store: Record<string, unknown>[] = []
  let matchTries = 0
  await signIn(page, ADMIN)
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    const game = store[0]
    if (request.method() === 'GET') {
      if (path === '/api/admin/tournament')
        return answer(route, { json: { mode: 'stub', providerId: 1, tournamentId: 2, testTournamentId: 2, codes: [] } })
      if (path === '/api/admin/test-games') return answer(route, { json: { testGames: store } })
      if (path === '/api/admin/test-games/7')
        return answer(route, {
          json: { ...game, lobbyEvents: game.code && !game.match ? [{ at: AT, type: 'PracticeGameCreatedEvent', playerId: null, nickname: null, riotId: null }] : null },
        })
      return answer(route, { json: EMPTY_QUEUE })
    }
    record(sent, request)
    const body = request.postDataJSON()
    if (path === '/api/admin/test-games') {
      const sides = (body.sides as ({ playerId: number } | { riotId: string })[][]).map((side) =>
        side.map((p) =>
          'playerId' in p
            ? { playerId: p.playerId, nickname: player.nickname, riotId: null, linked: true }
            : { playerId: null, nickname: null, riotId: p.riotId, linked: false },
        ),
      )
      store.unshift({ id: 7, name: body.name, createdAt: AT, createdBy: { id: 1, name: 'Admin' }, sides, code: null, match: null, lines: null, lobbyEvents: null })
      return answer(route, { status: 201, json: store[0] })
    }
    if (path.endsWith('/code')) {
      game.code = code('STUB05138-e082e957-5c69-455c-9de8-a31c7d57428a', { testGameId: 7 })
      return answer(route, {
        status: 201,
        json: { code: game.code, missing: [{ playerId: null, nickname: null, riotId: 'gala#zone', teamId: null }] },
      })
    }
    if (path.endsWith('/match')) {
      if (matchTries++ === 0) return answer(route, { status: 404, json: { error: 'match_not_found' } })
      game.match = { matchId: body.matchId, queueId: 420, duration: 1902, winner: 'blue', playedAt: AT, attachedAt: AT }
      const line = (who: object, champion: string, position: string, kills: number, deaths: number, assists: number) => ({
        ...who,
        side: 'blue',
        win: true,
        position,
        champion: { id: champion, name: champion },
        kills,
        deaths,
        assists,
        cs: 241,
        gold: 14200,
        damage: 26100,
        visionScore: 22,
        killParticipation: 61.5,
        damageShare: 28.3,
      })
      game.lines = [
        line({ playerId: player.playerId, nickname: player.nickname, riotId: null }, 'Garen', 'top', 7, 2, 9),
        line({ playerId: null, nickname: null, riotId: 'gala#zone' }, 'Lux', 'support', 2, 4, 18),
      ]
      return answer(route, { json: game })
    }
    if (request.method() === 'DELETE') {
      store.length = 0
      return answer(route, { status: 204 })
    }
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=teste')
  await expect(page.getByRole('group', { name: 'Códigos de torneio' })).toContainText('Códigos de teste da Riot')
  await expect(page.getByText('Nenhum jogo de teste.')).toBeVisible()

  // The form: a season player on blue, a Riot ID on red; the refusals.
  await page.getByRole('button', { name: 'Novo jogo de teste' }).click()
  const form = page.getByRole('form', { name: 'Novo jogo de teste' })
  await form.getByLabel('Nome', { exact: true }).fill('Teste do pipeline')
  const blue = form.getByRole('group', { name: 'Lado azul' })
  const red = form.getByRole('group', { name: 'Lado vermelho' })
  await blue.getByLabel('Adicionar ao Lado azul').fill(player.nickname)
  await blue.getByLabel('Adicionar ao Lado azul').press('Enter')
  await expect(blue.getByRole('listitem')).toHaveText([new RegExp(player.nickname)])
  await red.getByLabel('Adicionar ao Lado vermelho').fill('gala#zone')
  await red.getByRole('button', { name: 'Adicionar' }).click()
  await expect(red.getByRole('listitem')).toHaveText([/gala#zone/])
  await blue.getByLabel('Adicionar ao Lado azul').fill('gala#zone')
  await blue.getByRole('button', { name: 'Adicionar' }).click()
  await expect(blue.getByText('Essa pessoa já está em um lado.')).toBeVisible()
  await blue.getByLabel('Adicionar ao Lado azul').fill('ninguém')
  await blue.getByRole('button', { name: 'Adicionar' }).click()
  await expect(blue.getByText('Escolha um jogador da lista ou escreva Nome#TAG.')).toBeVisible()
  await form.getByRole('button', { name: 'Criar' }).click()
  await expect(form).toHaveCount(0)
  expect(sent[0]).toEqual({
    call: 'POST /api/admin/test-games',
    body: { name: 'Teste do pipeline', sides: [[{ playerId: player.playerId }], [{ riotId: 'gala#zone' }]] },
  })

  // The new game opens: its sides and whether Riot knows each account.
  const card = page.getByRole('article', { name: 'Teste do pipeline' })
  await expect(card).toContainText('por Admin')
  await expect(card.getByRole('button', { name: 'Fechar' })).toHaveAttribute('aria-expanded', 'true')
  const sides = card.getByRole('group', { name: 'Lados' })
  await expect(sides.getByRole('list', { name: 'Lado azul' })).toContainText(`${player.nickname}Conta encontrada`)
  await expect(sides.getByRole('list', { name: 'Lado vermelho' })).toContainText('gala#zoneConta ainda não encontrada')

  // A code, who cannot get in, and the lobby's events while it waits.
  await card.getByRole('button', { name: 'Gerar código' }).click()
  await expect(card.getByRole('status').filter({ hasText: 'Código gerado' })).toBeVisible()
  await expect(card.locator('code')).toHaveText('STUB05138-e082e957-5c69-455c-9de8-a31c7d57428a')
  await expect(card.getByText(/Sem conta da Riot vinculada: gala#zone/)).toBeVisible()
  await expect(card.getByRole('list', { name: 'Sala' })).toContainText('PracticeGameCreatedEvent')
  await expect(card.getByRole('button', { name: 'Atualizar' })).toBeVisible()
  await expect(card.locator('.series-edit__head .chip')).toHaveText('Aguardando a partida')

  // The match: a refusal first, then the box score.
  await card.getByLabel('ID da partida').fill('BR1_3310192592')
  await card.getByRole('button', { name: 'Ler partida' }).click()
  await expect(card.getByRole('alert')).toContainText('A Riot não tem essa partida.')
  await card.getByRole('button', { name: 'Ler partida' }).click()
  await expect(card.getByRole('status').filter({ hasText: 'Partida lida' })).toBeVisible()
  const box = card.getByRole('region', { name: 'Placar da partida BR1_3310192592' })
  await expect(box.getByRole('row')).toHaveCount(6) // the header, two side rows, two lines, the empty red side
  await expect(box).toContainText('Garen')
  await expect(box).toContainText(player.nickname)
  await expect(box).toContainText('7/2/9')
  await expect(box).toContainText('gala#zone')
  await expect(box).toContainText('Ninguém da liga neste lado.')
  await expect(card).toContainText('BR1_3310192592 · Ranqueada Solo/Duo · 31:42')
  await expect(card.locator('.series-edit__head .chip')).toHaveText('Partida lida')
  expect(sent.map((s) => s.call)).toEqual([
    'POST /api/admin/test-games',
    'POST /api/admin/test-games/7/code',
    'PUT /api/admin/test-games/7/match',
    'PUT /api/admin/test-games/7/match',
  ])
  expect(await overflow(page)).toBe(0)

  // Delete confirms in place.
  await card.getByRole('button', { name: 'Apagar', exact: true }).click()
  await card.getByRole('button', { name: 'Apagar Teste do pipeline' }).click()
  await expect(card).toHaveCount(0)
  await expect(page.getByText('Nenhum jogo de teste.')).toBeVisible()
  expect(sent.at(-1)?.call).toBe('DELETE /api/admin/test-games/7')
})

test('says tournament codes are off and offers none, while a test game still reads a match', async ({ page, request }) => {
  const ids = await seasonIds(request)
  await signIn(page, ADMIN)
  await page.route('**/api/admin/**', async (route) => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/admin/tournament')
      return answer(route, { json: { mode: 'off', providerId: null, tournamentId: null, testTournamentId: null, codes: [] } })
    if (path === '/api/admin/test-games')
      return answer(route, {
        json: {
          testGames: [{ id: 3, name: 'Sem código', createdAt: AT, createdBy: { id: 1, name: 'Admin' }, sides: [[], []], code: null, match: null, lines: null, lobbyEvents: null }],
        },
      })
    if (path === '/api/admin/test-games/3')
      return answer(route, {
        json: { id: 3, name: 'Sem código', createdAt: AT, createdBy: { id: 1, name: 'Admin' }, sides: [[], []], code: null, match: null, lines: [], lobbyEvents: null },
      })
    return answer(route, { json: EMPTY_QUEUE })
  })

  await page.goto('/admin?aba=jogos')
  await expect(page.getByRole('group', { name: 'Códigos de torneio' })).toContainText('Códigos de torneio desligados')
  const card = page.locator(`#serie-${ids.round1}`)
  await card.getByRole('button', { name: 'Editar' }).click()
  await expect(card.getByRole('button', { name: 'Salvar resultado' })).toBeVisible()
  await expect(card.getByRole('group', { name: 'Códigos de torneio' })).toHaveCount(0)

  // The test game tab is off the bar until the Tournament API is approved;
  // its URL still opens it.
  await expect(page.getByRole('button', { name: 'Jogo de teste', exact: true })).toHaveCount(0)
  await page.goto('/admin?aba=teste')
  await expect(page.getByRole('button', { name: 'Jogo de teste', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('group', { name: 'Códigos de torneio' })).toContainText('Códigos de torneio desligados')
  const game = page.getByRole('article', { name: 'Sem código' })
  await game.getByRole('button', { name: 'Abrir' }).click()
  await expect(game.getByRole('group', { name: 'Lados' })).toContainText('Qualquer um com o código.')
  await expect(game.getByRole('button', { name: 'Ler partida' })).toBeVisible()
  await expect(game.getByRole('button', { name: /Gerar/ })).toHaveCount(0)
  expect(await overflow(page)).toBe(0)
})

test('warns when the tournament mode cannot be read, keeps the series editable, and retries', async ({ page, request }) => {
  const ids = await seasonIds(request)
  let failing = true
  await signIn(page, ADMIN)
  await page.route('**/api/admin/**', async (route) => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/admin/tournament') {
      if (failing) return answer(route, { status: 500 })
      return answer(route, { json: { mode: 'stub', providerId: 1, tournamentId: 2, testTournamentId: 2, codes: [] } })
    }
    return answer(route, { json: EMPTY_QUEUE })
  })

  await page.goto('/admin?aba=jogos')
  const banner = page.getByRole('group', { name: 'Códigos de torneio' }).first()
  await expect(banner).toContainText('Não deu para ver o modo dos códigos de torneio')
  await expect(banner).toContainText('Algo deu errado no servidor.')
  const card = page.locator(`#serie-${ids.round1}`)
  await card.getByRole('button', { name: 'Editar' }).click()
  await expect(card.getByRole('button', { name: 'Salvar resultado' })).toBeVisible()
  await expect(card.getByRole('group', { name: 'Códigos de torneio' })).toHaveCount(0)
  expect(await overflow(page)).toBe(0)

  // Retry: the mode comes through and the open editor gets its codes part.
  failing = false
  await banner.getByRole('button', { name: 'Tentar de novo' }).click()
  await expect(banner).toContainText('Códigos de teste da Riot')
  await expect(card.getByRole('group', { name: 'Códigos de torneio' })).toBeVisible()
})

test('manages teams: creates one from an application, edits one, removes one with a disposition per player', async ({ page, request }) => {
  const season = await (await request.get('/api/season')).json()
  const kono = season.teams.find((t: { tag: string }) => t.tag === 'KONO')
  const konoRoster: { playerId: number; nickname: string }[] = kono.roster
  const sent: { call: string; type?: string; body: unknown }[] = []
  let started = false // the first stage's Monday is past
  const application = {
    id: 3,
    tag: 'NOVA',
    name: 'Nova Esports',
    color: '#2e6afe',
    status: 'approved',
    createdAt: AT,
    decidedAt: AT,
    user: { id: 9, discordId: '9', name: 'Nelly' },
    players: [
      { nickname: 'Ana', riotId: 'Ana#BR1', position: 'top' },
      { nickname: 'Bia', riotId: 'Bia#BR1', position: 'jungle' },
      { nickname: 'Cris', riotId: 'Cris#BR1', position: 'mid' },
      { nickname: 'Duda', riotId: 'Duda#BR1', position: 'bot' },
      { nickname: 'Edu', riotId: 'Edu#BR1', position: 'support' },
    ],
  }
  const zed = { id: 901, slug: 'zed', nickname: 'Zed', riotId: 'zed#br1', team: null, president: false, freeAgent: true, substitute: false, linked: false, role: 'jungle' }
  await signIn(page, ADMIN)
  await page.route('**/api/season', async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    // The first round starts far ahead, or is past: the tab's state follows.
    json.stages[0].startsOn = started ? '2020-01-06' : '2099-12-06'
    return answer(route, { response, json })
  })
  await page.route('**/api/players', (route) => answer(route, { json: { teams: [], players: [zed] } }))
  await page.route('**/api/admin/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (request.method() === 'GET') {
      if (path === '/api/admin/team-applications') return answer(route, { json: { applications: [application] } })
      if (path === '/api/admin/rosters') return answer(route, { json: { rosters: [] } })
      return answer(route, {
        json: { claims: [], freeAgents: [], teamApplications: [], signings: [], proposals: [], riotIds: [], confirmations: [], releases: [], trades: [] },
      })
    }
    const type = request.headers()['content-type']
    sent.push({ call: `${request.method()} ${path}`, type, body: type === 'application/json' ? request.postDataJSON() : null })
    if (path === '/api/admin/teams') return answer(route, { json: { id: 77, failed: [{ index: 1, error: 'nickname_taken' }] } })
    if (path.endsWith('/remove')) return answer(route, { json: { withdrawn: false, series: 5 } })
    return answer(route, { status: 204 })
  })

  await page.goto('/admin?aba=times')
  await expect(page.getByText(/Os times da temporada/)).toBeVisible()
  const newTeam = page.getByRole('button', { name: 'Novo time' })
  await newTeam.click()
  const form = page.getByRole('form', { name: 'Novo time' })
  await expect(newTeam).toHaveAttribute('aria-expanded', 'true')

  // The approved application fills the form in.
  await form.getByRole('combobox', { name: 'A partir da inscrição' }).selectOption('3')
  await form.getByRole('button', { name: 'Preencher' }).click()
  await expect(form.getByRole('textbox', { name: 'Sigla' })).toHaveValue('NOVA')
  await expect(form.getByRole('textbox', { name: 'Nome do time' })).toHaveValue('Nova Esports')
  await expect(form.getByText(/Boa: a sigla lê bem/)).toBeVisible()
  await expect(form.getByRole('button', { name: /^Remover / })).toHaveCount(5)
  await form.getByRole('button', { name: 'Remover Edu' }).click()
  await expect(form.getByRole('button', { name: /^Remover / })).toHaveCount(4)

  // A free agent from the board, and the image with its zoom.
  await form.getByRole('combobox', { name: 'Free agent do quadro' }).selectOption('901')
  await form.getByRole('button', { name: 'Adicionar free agent' }).click()
  await expect(form.getByText('Zed')).toBeVisible()
  await expect(form.getByText('Free agent', { exact: true })).toBeVisible()
  const chooser = page.waitForEvent('filechooser')
  await form.getByRole('button', { name: 'Escolher imagem' }).click()
  await (await chooser).setFiles({ name: 'nova.png', mimeType: 'image/png', buffer: makePng(30, 10, () => [30, 60, 220]) })
  await expect(form.getByRole('slider', { name: 'Zoom' })).toHaveValue('100')
  await expect(form.getByRole('img', { name: 'Prévia da imagem de Nova Esports' })).toBeVisible()
  expect(await overflow(page)).toBe(0)

  await form.getByRole('button', { name: 'Criar time' }).click()
  await expect(form).toHaveCount(0)
  await expect(page.getByText('Nova Esports criado')).toBeVisible()
  await expect(newTeam).toBeFocused()
  const notice = page.getByRole('status').filter({ hasText: 'Ficaram de fora de Nova Esports' })
  await expect(notice).toContainText('Bia (Bia#BR1): Esse nick já é de outro jogador.')
  expect(sent.map((s) => s.call)).toEqual(['POST /api/admin/teams', 'PUT /api/admin/teams/77/logo'])
  expect(sent[0].body).toEqual({
    tag: 'NOVA',
    name: 'Nova Esports',
    color: '#2e6afe',
    players: application.players.slice(0, 4),
    freeAgents: [{ playerId: 901, position: '' }],
    applicationId: 3,
  })
  expect(sent[1].type).toBe('image/png')

  // Edit: the name, the tag still free to change before the season.
  const card = page.getByRole('article', { name: 'Kono' })
  await card.getByRole('button', { name: 'Editar Kono' }).click()
  const edit = card.getByRole('form', { name: 'Editar Kono' })
  await expect(edit.getByRole('textbox', { name: 'Sigla' })).toBeEnabled()
  await edit.getByRole('textbox', { name: 'Nome do time' }).fill('Kono Dio Da')
  await edit.getByRole('button', { name: 'Salvar' }).click()
  await expect(edit).toHaveCount(0)
  await expect(card.getByText('Time salvo')).toBeVisible()
  expect(sent[2]).toMatchObject({ call: `PATCH /api/admin/teams/${kono.id}`, body: { tag: 'KONO', name: 'Kono Dio Da', color: kono.color } })

  // Remove: no result yet, so the team and its series go; the first player
  // becomes a free agent, the others leave the season.
  await card.getByRole('button', { name: 'Remover Kono' }).click()
  const confirm = card.getByRole('group', { name: 'Remover Kono' })
  await expect(confirm).toContainText('Kono ainda não tem resultado')
  await expect(confirm.getByRole('button', { name: 'Remover Kono' })).toBeFocused()
  const first = confirm.getByRole('group', { name: `Destino de ${konoRoster[0].nickname}` })
  await expect(first.getByRole('button', { name: 'Sai da temporada' })).toHaveAttribute('aria-pressed', 'true')
  await first.getByRole('button', { name: 'Vira free agent' }).click()
  await confirm.getByRole('button', { name: 'Remover Kono' }).click()
  await expect(confirm).toHaveCount(0)
  await expect(card.getByText('Kono removido')).toBeVisible()
  expect(sent[3]).toEqual({
    call: `POST /api/admin/teams/${kono.id}/remove`,
    type: 'application/json',
    body: { players: Object.fromEntries(konoRoster.map((r, i) => [String(r.playerId), i === 0 ? 'free_agent' : 'remove'])) },
  })
  expect(await overflow(page)).toBe(0)

  // Once the season started: no new team; the tag still changes (2026-12-09).
  started = true
  await page.reload()
  await expect(page.getByText(/A temporada começou/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Novo time' })).toHaveCount(0)
  await card.getByRole('button', { name: 'Editar Kono' }).click()
  await expect(card.getByRole('textbox', { name: 'Sigla' })).toBeEnabled()
  expect(await overflow(page)).toBe(0)
})
