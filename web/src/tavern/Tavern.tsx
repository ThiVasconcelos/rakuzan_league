import { useCallback, useEffect, useId, useRef, useState, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { isPassword, readFlag, writeFlag } from './progress'
import { SystemWindow } from './SystemWindow'
import { type StopId, World } from './world'
import './tavern.css'

// The tavern (docs/tavern.md). Desktop gets the first-person walk; narrow
// or touch screens, and browsers without WebGL, skip it: the password,
// then the table.

const DESKTOP = '(min-width: 768px) and (pointer: fine)'
const REDUCED_MOTION = '(prefers-reduced-motion: reduce)'
const FIRST_STOPS: readonly StopId[] = ['mouth', 'inside']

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

export default function Tavern() {
  const desktop = useMedia(DESKTOP)
  const [webgl, setWebgl] = useState(true)
  const noWebgl = useCallback(() => setWebgl(false), [])
  return desktop && webgl ? <Walk onFail={noWebgl} /> : <Fallback />
}

type DoorState = 'closed' | 'knocking' | 'ask' | 'wrong' | 'right' | 'known'

function Walk({ onFail }: { onFail: () => void }) {
  const { t } = useTranslation('tavern')
  const stage = useRef<HTMLDivElement>(null)
  const world = useRef<World | null>(null)
  const [stop, setStop] = useState<StopId>('mouth')
  const [moving, setMoving] = useState(false)
  const [door, setDoor] = useState<DoorState>('closed')
  const [systemOpen, setSystemOpen] = useState(false)
  const [skip, setSkip] = useState(() => readFlag('skip'))

  useEffect(() => {
    let created: World
    try {
      created = new World(stage.current!, {
        motion: !matchMedia(REDUCED_MOTION).matches,
        onStop: (id) => {
          setStop(id)
          setMoving(false)
          if (id === 'table') {
            writeFlag('walked', true)
            setSystemOpen(true)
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

  const enter = async () => {
    setMoving(true)
    await world.current?.enter()
    setDoor('closed')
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
    } else if (stop === 'table') {
      setSystemOpen(true)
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

  const caption = door === 'closed' ? t(`stops.${stop}`) : t(`door.${door}`)

  return (
    <main className="tavern">
      <h1 className="sr-only">{t('title')}</h1>
      <div className="tavern__stage" ref={stage} onClick={forward} />
      <Link className="btn btn--ghost btn--sm tavern__exit" to="/">
        {t('exit')}
      </Link>

      <section className="tavern__box" hidden={systemOpen}>
        <p className="tavern__caption" aria-live="polite">
          {caption}
        </p>
        {(door === 'ask' || door === 'wrong') && <Slot wrong={door === 'wrong'} onAnswer={answer} />}
        <div className="tavern__actions">
          <button className="btn btn--ghost btn--sm" type="button" onClick={back} disabled={busy || (door === 'closed' && FIRST_STOPS.includes(stop))}>
            {t('walk.back')}
          </button>
          {stop === 'door' ? (
            <button className="btn btn--primary btn--sm" type="button" onClick={forward} disabled={busy || door !== 'closed'}>
              {t('door.knock')}
            </button>
          ) : stop === 'table' ? (
            <button className="btn btn--primary btn--sm" type="button" onClick={forward} disabled={busy}>
              {t('system.reopen')}
            </button>
          ) : (
            <button className="btn btn--primary btn--sm" type="button" onClick={forward} disabled={busy}>
              {t('walk.forward')}
            </button>
          )}
          <p className="tavern__hint">{t('walk.hint')}</p>
        </div>
      </section>

      <SystemWindow
        open={systemOpen}
        onClose={() => setSystemOpen(false)}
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
// still asked once, then the system window; closing it leaves a way back in.
function Fallback() {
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
      <SystemWindow open={open} onClose={() => setOpen(false)} note={t('fallback.note')} />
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
