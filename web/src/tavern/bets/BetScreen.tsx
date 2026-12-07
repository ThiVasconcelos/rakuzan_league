import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { type Season, useSeason } from '../../api'
import { DiscordMark } from '../../auth/DiscordMark'
import { rememberSignInPage, SIGN_IN_URL } from '../../auth/useMe'
import { Icon } from '../../components/Icon'
import { formatDateTime, formatNumber } from '../../format'
import { JOIN_PATH } from '../../routes'
import { useTavernSeat } from '../access'
import { type ErrorCode, errorOf, type Notification, type Outcome, type Table, type TableState, takeAlms, takeLoan } from './api'
import { type Fixtures, fixturesOf, useFixtureName } from './fixtures'
import { formatOdds } from './payout'
import { Leaderboard } from './Leaderboard'
import { SeriesBet } from './SeriesBet'
import { SlotMachine } from './SlotMachine'
import { Tickets } from './Tickets'
import { type Write, WriteStatus } from './WriteStatus'

// The bet screen inside the system window (docs/tavern.md): the wallet,
// Sivir's news, the open series, the broke's way out, the slot machine and
// the alley's rich.

export type Tab = 'bets' | 'slot' | 'tickets' | 'rich'
const TABS: Tab[] = ['bets', 'slot', 'tickets', 'rich']

// The table is loaded once by the tavern page (useTable), so Sivir's news
// is read before the window opens and never fetched twice.
export interface TableProps {
  state: TableState
  show: (table: Table) => void
  retry: () => void
}

// The broke's two ways out, each a write of its own.
const CLAIMS = ['alms', 'loan'] as const

export function BetScreen({ state: table, show, retry, tab }: TableProps & { tab?: Tab }) {
  const { t } = useTranslation(['tavern', 'translation'])
  const [season, retrySeason] = useSeason()

  if (table.status === 'error') return <Gate code={table.code} retry={retry} />
  if (season.status === 'error') return <Failed message={t(`errors.${season.code}`)} retry={retrySeason} />
  if (table.status === 'loading' || season.status === 'loading')
    return (
      <div className="bet-screen__loading" aria-busy="true">
        <span className="skeleton skeleton--title" aria-hidden="true" />
        <span className="skeleton" aria-hidden="true" />
        <span className="skeleton skeleton--short" aria-hidden="true" />
        <span className="sr-only" role="status">
          {t('system.loading')}
        </span>
      </div>
    )
  return <Board table={table.table} season={season.season} onTable={show} initialTab={tab} />
}

// Why the table stays closed, and the way in when there is one.
function Gate({ code, retry }: { code: ErrorCode; retry: () => void }) {
  const { t } = useTranslation(['tavern', 'auth'])
  switch (code) {
    case 'unauthorized':
      return (
        <div className="bet-screen__gate">
          <p>{t('gate.signedOut')}</p>
          <a className="btn btn--primary" href={SIGN_IN_URL} onClick={rememberSignInPage}>
            <DiscordMark />
            {t('signIn', { ns: 'auth' })}
          </a>
          <p className="bet-screen__aside">
            {t('gate.notYet')}{' '}
            <Link className="text-link" to={JOIN_PATH}>
              {t('gate.join')}
            </Link>
          </p>
        </div>
      )
    case 'not_participant':
      return <SeatGate retry={retry} />
    case 'auth_disabled':
    case 'season_not_found':
      return (
        <div className="bet-screen__gate">
          <p>{t(`errors.${code}`)}</p>
        </div>
      )
    default:
      return <Failed message={t(`errors.${code}`)} retry={retry} />
  }
}

// No seat yet (docs/tavern.md, Access): the way in depends on the mode —
// closed: join the league; approval: ask, then wait; open: sit (the table
// seats on its own; only a rejected guest lands here).
function SeatGate({ retry }: { retry: () => void }) {
  const { t } = useTranslation('tavern')
  const { access, busy, failed, request } = useTavernSeat()
  const mode = access?.mode ?? 'closed'
  const status = access?.status ?? 'none'
  if (status === 'rejected')
    return (
      <div className="bet-screen__gate">
        <p>{t('gate.rejected')}</p>
      </div>
    )
  if (status === 'pending')
    return (
      <div className="bet-screen__gate">
        <p role="status">{t('gate.pending')}</p>
        <button className="btn btn--ghost btn--sm" type="button" onClick={retry}>
          {t('gate.check')}
        </button>
      </div>
    )
  if (mode === 'approval')
    return (
      <div className="bet-screen__gate">
        <p>{t('gate.askToSit')}</p>
        <button className="btn btn--primary" type="button" disabled={busy} onClick={() => void request()}>
          {t('gate.ask')}
        </button>
        {failed && (
          <p className="panel-status panel-status--error" role="alert">
            {t('errors.internal')}
          </p>
        )}
        <p className="bet-screen__aside">
          {t('gate.orJoin')}{' '}
          <Link className="text-link" to={JOIN_PATH}>
            {t('gate.join')}
          </Link>
        </p>
      </div>
    )
  if (mode === 'open')
    return (
      <div className="bet-screen__gate">
        <p>{t('gate.openSeat')}</p>
        <button className="btn btn--primary" type="button" disabled={busy} onClick={() => void request().then(retry)}>
          {t('gate.sit')}
        </button>
      </div>
    )
  return (
    <div className="bet-screen__gate">
      <p>{t('gate.notParticipant')}</p>
      <Link className="btn btn--primary" to={JOIN_PATH}>
        {t('gate.join')}
      </Link>
    </div>
  )
}

function Failed({ message, retry }: { message: string; retry: () => void }) {
  const { t } = useTranslation()
  return (
    <div className="bet-screen__gate">
      <p role="alert">{message}</p>
      <button className="btn btn--primary" type="button" onClick={retry}>
        {t('state.retry')}
      </button>
    </div>
  )
}

function Board({ table, season, onTable, initialTab }: { table: Table; season: Season; onTable: (table: Table) => void; initialTab?: Tab }) {
  const { t, i18n } = useTranslation('tavern')
  const [tab, setTab] = useState<Tab>(initialTab ?? 'bets')
  const fixtures = useMemo(() => fixturesOf(season), [season])
  const n = (value: number) => formatNumber(value, i18n.language)

  const [busy, setBusy] = useState<string | null>(null)
  const [status, setStatus] = useState<Write['status']>(null)
  const run = useCallback<Write['run']>(
    async (key, write, done) => {
      setBusy(key)
      setStatus(null)
      try {
        const answer = await write()
        onTable(answer)
        setStatus({ key, ok: true, text: done(answer) })
      } catch (err) {
        setStatus({ key, ok: false, text: t(`errors.${errorOf(err).code}`) })
      } finally {
        setBusy(null)
      }
    },
    [onTable, t],
  )
  const write: Write = { busy, status, run }

  const { wallet } = table
  return (
    <div className="bet-screen">
      <dl className="bet-wallet">
        <div className="bet-wallet__item bet-wallet__item--main">
          <dt>{t('wallet.balance')}</dt>
          <dd>
            <span className="bet-wallet__value">{n(wallet.balance)}</span> {t('wallet.currency')}
            {wallet.broke && <span className="chip chip--warning">{t('wallet.broke')}</span>}
            {/* A claim that lifted the balance closes the broke panel: its outcome shows here. */}
            {!wallet.broke && <WriteStatus write={write} name={CLAIMS} />}
          </dd>
        </div>
        {wallet.debt > 0 && (
          <div className="bet-wallet__item">
            <dt>{t('wallet.debt')}</dt>
            <dd>
              <span className="bet-wallet__value bet-wallet__value--sm">{n(wallet.debt)}</span>
            </dd>
          </div>
        )}
        <div className="bet-wallet__item">
          <dt>{t('wallet.pot')}</dt>
          <dd>
            <span className="bet-wallet__value bet-wallet__value--sm">{n(table.pot)}</span>
          </dd>
        </div>
      </dl>

      <Fines notes={table.notifications} fixtures={fixtures} />

      <div className="segmented segmented--row bet-screen__tabs" role="group" aria-label={t('tabs.label')}>
        {/* The tickets show once the sale opened, or while the player holds some. */}
        {TABS.filter((id) => id !== 'tickets' || table.tickets.saleOpen || table.tickets.freeToPick || table.tickets.mine.length > 0).map((id) => (
          <button key={id} className="segmented__option" type="button" aria-pressed={tab === id} onClick={() => setTab(id)}>
            {t(`tabs.${id}`)}
          </button>
        ))}
      </div>

      {tab === 'bets' ? (
        <>
          {wallet.broke && <Broke table={table} write={write} />}
          <section className="bet-screen__section" aria-labelledby="bet-open-title">
            <h3 id="bet-open-title" className="bet-screen__title">
              {t('open.title')}
            </h3>
            {table.series.length > 0 ? (
              <ul className="bet-list">
                {table.series.map((series) => (
                  // A new form once the player can bet again (after alms or a loan).
                  <li key={`${series.seriesId}-${series.minStake > 0}`}>
                    <SeriesBet series={series} table={table} fixtures={fixtures} write={write} />
                  </li>
                ))}
              </ul>
            ) : (
              <p className="bet-screen__empty">
                {t('open.none')}{' '}
                {table.nextOpens
                  ? t('open.next', { when: formatDateTime(table.nextOpens, i18n.language, fixtures.timezone) })
                  : t('open.over')}
              </p>
            )}
          </section>
          <History table={table} fixtures={fixtures} />
        </>
      ) : tab === 'slot' ? (
        <SlotMachine table={table} onTable={onTable} />
      ) : tab === 'tickets' ? (
        <Tickets table={table} write={write} />
      ) : (
        <Leaderboard table={table} />
      )}
    </div>
  )
}

// Sivir's news since the window opened: what she stole, and where.
function Fines({ notes, fixtures }: { notes: Notification[]; fixtures: Fixtures }) {
  const { t, i18n } = useTranslation('tavern')
  const name = useFixtureName(fixtures)
  const fines = notes.filter((note) => note.kind === 'fine')
  if (fines.length === 0) return null
  const n = (value: number) => formatNumber(value, i18n.language)
  const total = -fines.reduce((sum, note) => sum + note.amount, 0)
  const series = (note: Notification) => (note.seriesId ? name(note.seriesId) : '')
  return (
    <div className="notice notice--warning bet-fines" role="alert">
      <span className="notice__title">{t('fines.title', { count: total, n: n(total) })}</span>
      {fines.length === 1 ? (
        <p>{t('fines.one', { series: series(fines[0]) })}</p>
      ) : (
        <ul className="bet-fines__list">
          {fines.map((note) => (
            <li key={`${note.seriesId}-${note.at}`}>{t('fines.item', { series: series(note), n: n(-note.amount) })}</li>
          ))}
        </ul>
      )}
    </div>
  )
}

// Zero Krakens: Samira's alms and Vel'Koz's tab, each while it lasts. Shown
// while broke only; a claim's outcome then shows under the balance.
function Broke({ table, write }: { table: Table; write: Write }) {
  const { t, i18n } = useTranslation('tavern')
  const n = (value: number) => formatNumber(value, i18n.language)
  const { rules } = table
  // The server says whether alms are left this week (a stage has always
  // started by then: bets open with it).
  const help = [
    {
      key: CLAIMS[0],
      ready: table.almsReady,
      body: t('broke.alms.body', { count: rules.almsPerRound, n: n(rules.almsPerRound) }),
      take: () => write.run('alms', takeAlms, () => t('broke.alms.done', { count: rules.almsPerRound, n: n(rules.almsPerRound) })),
    },
    // Vel'Koz lends nothing for now (the user, 2026-12-06: "os Soberanos
    // não vão dar nada a ninguém por enquanto"); the engine still can.
    {
      key: CLAIMS[1],
      ready: false,
      body: t('broke.loan.body', {
        count: rules.loansPerSeason,
        n: n(rules.loansPerSeason),
        amount: n(rules.loanAmount),
        repayment: n(rules.loanRepayment),
      }),
      take: () => write.run('loan', takeLoan, () => t('broke.loan.done', { count: rules.loanAmount, n: n(rules.loanAmount) })),
    },
  ] as const
  return (
    <section className="bet-broke" aria-labelledby="bet-broke-title">
      <h3 id="bet-broke-title" className="bet-screen__title">
        {t('broke.title')}
      </h3>
      <p className="bet-screen__aside">{t('broke.lead')}</p>
      <ul className="bet-broke__list">
        {help.map((h) => (
          <li key={h.key} className="bet-broke__item">
            <div>
              <p className="bet-broke__name">{t(`broke.${h.key}.title`)}</p>
              <p className="bet-screen__aside">{h.ready ? h.body : t(`broke.${h.key}.used`)}</p>
            </div>
            <button
              className="btn btn--primary btn--sm"
              type="button"
              disabled={!h.ready || write.busy !== null}
              aria-busy={write.busy === h.key || undefined}
              onClick={h.take}
            >
              {t(`broke.${h.key}.take`)}
            </button>
            <WriteStatus write={write} name={h.key} />
          </li>
        ))}
      </ul>
    </section>
  )
}

// The player's bets whose windows closed, newest first: awaiting a
// result, or how settling went.
function History({ table, fixtures }: { table: Table; fixtures: Fixtures }) {
  const { t, i18n } = useTranslation('tavern')
  const name = useFixtureName(fixtures)
  const open = new Set(table.series.map((s) => s.seriesId))
  const past = table.bets.filter((bet) => !open.has(bet.seriesId)).reverse()
  if (past.length === 0) return null
  const n = (value: number) => formatNumber(value, i18n.language)
  return (
    <section className="bet-screen__section" aria-labelledby="bet-history-title">
      <h3 id="bet-history-title" className="bet-screen__title">
        {t('mine.title')}
      </h3>
      <ul className="bet-history">
        {past.map((bet) => {
          const outcome = OUTCOMES[bet.outcome]
          return (
            <li key={bet.seriesId} className="bet-history__row">
              <span className="bet-history__fixture">{name(bet.seriesId)}</span>
              <span className="bet-history__bet">
                {t('mine.bet', { n: n(bet.stake), team: fixtures.teams.get(bet.teamId)?.tag ?? '', odds: formatOdds(bet.odds, i18n.language) })}
              </span>
              <span className={`chip ${outcome.chip}`}>
                <Icon name={outcome.icon} />
                {/* A lost bet's raise after the close came back: say so. */}
                {t(bet.outcome === 'lost' && bet.returned > 0 ? 'mine.lostRefund' : `mine.${bet.outcome}`, {
                  n: n(bet.returned),
                })}
              </span>
            </li>
          )
        })}
      </ul>
    </section>
  )
}

// A bet's outcome chip (design-manual → Chip), as the server judged it.
const OUTCOMES = {
  pending: { chip: 'chip--accent', icon: 'hourglass' },
  won: { chip: 'chip--success', icon: 'check' },
  lost: { chip: '', icon: 'cross' },
  refunded: { chip: '', icon: 'flag' },
} as const satisfies Record<Outcome, { chip: string; icon: string }>
