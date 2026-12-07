import { useCallback, useEffect, useId, useRef, useState, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { formatNumber } from '../format'
import { errorOf, type Table, type TableState, takeAlms, useTable } from './bets/api'
import type { Tab } from './bets/BetScreen'
import { isPassword, readFlag, writeFlag } from './progress'
import { SystemWindow } from './SystemWindow'
import { type StopId, type Who, World } from './world'
import './tavern.css'

// The tavern (docs/tavern.md). Desktop gets the first-person walk; narrow
// or touch screens, and browsers without WebGL, skip it: the password,
// then the table. The table (balance, Sivir's news) is read once here, so
// the walk can stage the robbery before the window opens.

const DESKTOP = '(min-width: 768px) and (pointer: fine)'
const REDUCED_MOTION = '(prefers-reduced-motion: reduce)'
const FIRST_STOPS: readonly StopId[] = ['mouth', 'inside']
// The room's walk (bar, floor, machine, table) is off until the character
// models improve (the user, 2026-12-06): through the door, the system
// window opens at once, as on a phone. The code stays for when it is on.
const INTERIOR = false

// Who is at each stop, to talk to; how many lines each has (talk.<who>.N).
const COMPANY: Partial<Record<StopId, readonly Who[]>> = {
  lamps: ['cat'],
  bar: ['gragas', 'kaisa'],
  floor: ['samira', 'sivir'],
}
const LINES: Record<Who, number> = { cat: 4, gragas: 3, kaisa: 3, velkoz: 3, samira: 3, sivir: 3, garen: 1 }

function useMedia(query: string) {
  return useSyncExternalStore(
    (onChange) => {
      const media = matchMedia(query)
      media.addEventListener('change', onChange)
      return () => media.removeEventListener('change', onChange)
    },
    () => matchMedia(query).matches,
  )
}

// What Sivir stole since the last visit: the fines the table carries.
function stolen(state: TableState): number {
  if (state.status !== 'ready') return 0
  return -state.table.notifications.filter((n) => n.kind === 'fine').reduce((sum, n) => sum + n.amount, 0)
}

export default function Tavern() {
  const desktop = useMedia(DESKTOP)
  const [webgl, setWebgl] = useState(true)
  const noWebgl = useCallback(() => setWebgl(false), [])
  const [state, show, retry] = useTable()
  const table = { state, show, retry }
  return desktop && webgl ? <Walk onFail={noWebgl} table={table} /> : <Fallback table={table} />
}

interface TableHandle {
  state: TableState
  show: (table: Table) => void
  retry: () => void
}

type DoorState = 'closed' | 'knocking' | 'ask' | 'wrong' | 'right' | 'known'

function Walk({ onFail, table }: { onFail: () => void; table: TableHandle }) {
  const { t, i18n } = useTranslation('tavern')
  const stage = useRef<HTMLDivElement>(null)
  const world = useRef<World | null>(null)
  const [stop, setStop] = useState<StopId>('mouth')
  const [moving, setMoving] = useState(false)
  const [door, setDoor] = useState<DoorState>('closed')
  // Skip on: the window starts open (the user, 2026-12-07: "se o cara tá
  // com skip, quando entra no endereço vai direto pra aí" — with the walk
  // off, the inside stop alone never opened it, so it came up closed).
  const [systemOpen, setSystemOpen] = useState(() => readFlag('walked') && readFlag('skip'))
  const [tab, setTab] = useState<Tab>('bets')
  const [skip, setSkip] = useState(() => readFlag('skip'))
  // A line someone just said, shown in place of the stop's caption.
  const [said, setSaid] = useState<string | null>(null)
  const robbed = useRef(false)

  useEffect(() => {
    let created: World
    try {
      created = new World(stage.current!, {
        motion: !matchMedia(REDUCED_MOTION).matches,
        interior: INTERIOR,
        onStop: (id) => {
          setStop(id)
          setMoving(false)
          setSaid(null)
          if (id === 'table' || (id === 'inside' && !INTERIOR)) {
            writeFlag('walked', true)
            setTab('bets')
            if (id === 'table') setSystemOpen(true)
          }
        },
        onLost: onFail,
      })
    } catch (error) {
      // No WebGL, most likely; a bug (say, a palette too long) shows here.
      console.error(error)
      onFail()
      return
    }
    world.current = created
    if (readFlag('walked') && readFlag('skip')) created.showTable()
    return () => {
      created.dispose()
      world.current = null
    }
  }, [onFail])

  const open = (view: Tab) => {
    setTab(view)
    setSystemOpen(true)
  }

  // Through the door. Inside, Sivir robs whoever skipped a bet: she steps
  // up, the caption says how much, and she slips away (once per visit).
  const enter = async () => {
    setMoving(true)
    await world.current?.enter()
    setDoor('closed')
    const amount = stolen(table.state)
    if (amount > 0 && !robbed.current && world.current) {
      robbed.current = true
      setMoving(true)
      setSaid(t('talk.robbery', { n: formatNumber(amount, i18n.language) }))
      await world.current.robbery()
      setMoving(false)
    }
    if (!INTERIOR) setSystemOpen(true)
  }

  const knock = async () => {
    if (!world.current) return
    setDoor('knocking')
    await world.current.knock()
    if (readFlag('known')) {
      setDoor('known')
      await enter()
    } else {
      setDoor('ask')
    }
  }

  const answer = (right: boolean) => {
    if (!right) {
      setDoor('wrong')
      return
    }
    setDoor('right')
    void enter()
  }

  const busy = moving || systemOpen || (door !== 'closed' && door !== 'ask' && door !== 'wrong')

  const forward = () => {
    if (busy || !world.current) return
    if (stop === 'door') {
      if (door === 'closed') void knock()
    } else if (stop === 'table' || (stop === 'inside' && !INTERIOR)) {
      open('bets')
    } else if (world.current.walk(1)) {
      setMoving(true)
    }
  }

  const back = async () => {
    if (busy || !world.current) return
    // At the slot, back means stepping away from the door. The slot goes
    // first, so nobody answers it on the way out.
    if (door !== 'closed') {
      setDoor('closed')
      setMoving(true)
      await world.current.leaveDoor()
      setMoving(false)
    } else if (world.current.walk(-1)) {
      setMoving(true)
    }
  }

  // Samira's alms from the floor: she gives them only to a player under
  // the line, every few days; otherwise a brush-off (the user,
  // 2026-12-06). Vel'Koz lends nothing: a rude refusal.
  const askSamira = async () => {
    if (busy) return
    world.current?.talk('samira')
    const state = table.state
    if (state.status !== 'ready') return
    if (state.table.wallet.balance >= state.table.rules.almsBelow) {
      setSaid(t('talk.samira.notBroke'))
      return
    }
    if (!state.table.almsReady) {
      setSaid(t('talk.samira.taken'))
      return
    }
    setMoving(true)
    try {
      const answer = await takeAlms()
      table.show(answer)
      setSaid(t('talk.samira.gave', { n: formatNumber(state.table.rules.almsAmount, i18n.language) }))
    } catch (err) {
      setSaid(t(`errors.${errorOf(err).code}`))
    } finally {
      setMoving(false)
    }
  }
  const askVelkoz = () => {
    if (busy) return
    world.current?.talk('velkoz')
    setSaid(t('talk.velkoz.refuse'))
  }

  // Addressing someone: they react, and say one of their lines.
  const talk = (who: Who) => {
    if (busy) return
    world.current?.talk(who)
    // The lines are typed keys; the pick is random, so the key is built.
    const n = String(1 + Math.floor(Math.random() * LINES[who])) as '1'
    setSaid(t(`talk.${who}.${n}`))
  }

  // Arrows and Space walk, unless a control has focus and wants the key.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return
      const target = event.target as HTMLElement
      if (target.closest('input, textarea, select, dialog')) return
      if (event.key === ' ' && target.closest('button, a')) return
      if (event.key === 'ArrowUp' || event.key === 'ArrowRight' || event.key === ' ') {
        event.preventDefault()
        forward()
      } else if (event.key === 'ArrowDown' || event.key === 'ArrowLeft') {
        event.preventDefault()
        void back()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  })

  const caption = door !== 'closed' ? t(`door.${door}`) : (said ?? t(`stops.${stop}`))
  const company = door === 'closed' && INTERIOR ? (COMPANY[stop] ?? []) : []
  // Inside with the room off: only the window's button, no walking.
  const atTable = stop === 'table' || (stop === 'inside' && !INTERIOR)
  // In the dark past the door the window opens on its own: the box shows
  // nothing but the way to reopen it (the user, 2026-12-07: "já abre a
  // janela automaticamente, oculta isso").
  const dark = stop === 'inside' && !INTERIOR

  return (
    <main className="tavern">
      <h1 className="sr-only">{t('title')}</h1>
      <div className="tavern__stage" ref={stage} onClick={forward} />
      <Link className="btn btn--ghost btn--sm tavern__exit" to="/">
        {t('exit')}
      </Link>

      <section className="tavern__box" hidden={systemOpen || (dark && moving)}>
        {!dark && (
          <p className="tavern__caption" aria-live="polite">
            {caption}
          </p>
        )}
        {(door === 'ask' || door === 'wrong') && <Slot wrong={door === 'wrong'} onAnswer={answer} />}
        {(company.length > 0 || (stop === 'machine' && INTERIOR)) && (
          <div className="tavern__talk" role="group" aria-label={t('talk.label')}>
            {company.map((who) => (
              <button key={who} className="btn btn--ghost btn--sm" type="button" disabled={busy} onClick={() => talk(who)}>
                {t('talk.with', { who: t(`talk.names.${who}`) })}
              </button>
            ))}
            {stop === 'floor' && (
              <>
                <button className="btn btn--ghost btn--sm" type="button" disabled={busy} onClick={askSamira}>
                  {t('talk.ask.samira')}
                </button>
                <button className="btn btn--ghost btn--sm" type="button" disabled={busy} onClick={askVelkoz}>
                  {t('talk.ask.velkoz')}
                </button>
                <button
                  className="btn btn--primary btn--sm"
                  type="button"
                  disabled={busy}
                  onClick={() => {
                    if (world.current?.walkTo('table')) setMoving(true)
                  }}
                >
                  {t('talk.sit')}
                </button>
              </>
            )}
            {stop === 'machine' && (
              <button className="btn btn--primary btn--sm" type="button" disabled={busy} onClick={() => open('slot')}>
                {t('talk.play')}
              </button>
            )}
          </div>
        )}
        <div className="tavern__actions">
          {!atTable && (
            <button className="btn btn--ghost btn--sm" type="button" onClick={back} disabled={busy || (door === 'closed' && FIRST_STOPS.includes(stop))}>
              {t('walk.back')}
            </button>
          )}
          {stop === 'door' ? (
            <button className="btn btn--primary btn--sm" type="button" onClick={forward} disabled={busy || door !== 'closed'}>
              {t('door.knock')}
            </button>
          ) : atTable ? (
            <button className="btn btn--primary btn--sm" type="button" onClick={forward} disabled={busy}>
              {t('system.reopen')}
            </button>
          ) : (
            <button className="btn btn--primary btn--sm" type="button" onClick={forward} disabled={busy}>
              {t('walk.forward')}
            </button>
          )}
          {!dark && <p className="tavern__hint">{t('walk.hint')}</p>}
        </div>
      </section>

      <SystemWindow
        open={systemOpen}
        onClose={() => setSystemOpen(false)}
        persistent={!INTERIOR}
        tab={tab}
        {...table}
        skip={{
          on: skip,
          onChange: (on) => {
            writeFlag('skip', on)
            setSkip(on)
          },
        }}
      />
    </main>
  )
}

// Phones, tablets and browsers without WebGL: no walk. The password is
// still asked once, then the system window; closing it leaves a way back
// in. Sivir's robbery is the news in the window, with no scene.
function Fallback({ table }: { table: TableHandle }) {
  const { t } = useTranslation('tavern')
  const [known, setKnown] = useState(() => readFlag('known'))
  const [wrong, setWrong] = useState(false)
  const [open, setOpen] = useState(known)
  const answer = (right: boolean) => {
    setWrong(!right)
    setKnown(right)
    setOpen(right)
  }
  return (
    <main className="tavern tavern--fallback">
      <h1 className="sr-only">{t('title')}</h1>
      <Link className="btn btn--ghost btn--sm tavern__exit" to="/">
        {t('exit')}
      </Link>
      {!known && (
        <section className="tavern__box">
          <p className="tavern__caption" aria-live="polite">
            {t(wrong ? 'door.wrong' : 'door.ask')}
          </p>
          <Slot wrong={wrong} onAnswer={answer} />
        </section>
      )}
      {known && !open && (
        <button className="btn btn--primary" type="button" onClick={() => setOpen(true)}>
          {t('system.reopen')}
        </button>
      )}
      <SystemWindow open={open} onClose={() => setOpen(false)} persistent note={t('fallback.note')} {...table} />
    </main>
  )
}

// The door slot. A right answer is remembered: the doorman knows you.
function Slot({ wrong, onAnswer }: { wrong: boolean; onAnswer: (right: boolean) => void }) {
  const { t } = useTranslation('tavern')
  const id = useId()
  const errorId = useId()
  return (
    <form
      className="tavern__slot"
      onSubmit={(event) => {
        event.preventDefault()
        const right = isPassword(String(new FormData(event.currentTarget).get('password') ?? ''))
        if (right) writeFlag('known', true)
        onAnswer(right)
      }}
    >
      <div className="field">
        <label className="field__label" htmlFor={id}>
          {t('slot.label')}
        </label>
        <input
          id={id}
          name="password"
          className="input"
          autoFocus
          required
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          aria-invalid={wrong || undefined}
          aria-describedby={wrong ? errorId : undefined}
        />
        {wrong && (
          <p id={errorId} className="field__error">
            {t('slot.wrong')}
          </p>
        )}
      </div>
      <button className="btn btn--primary" type="submit">
        {t('slot.submit')}
      </button>
    </form>
  )
}
