import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { DiscordMark } from '../auth/DiscordMark'
import { rememberSignInPage, SIGN_IN_URL, useMe } from '../auth/useMe'
import { formatDay, formatNumber } from '../format'
import { Icon } from '../components/Icon'
import { championIcon } from '../players/card'
import { JOIN_PATH, TAVERN_PATH } from '../routes'
import { useTavernSeat } from '../tavern/access'
import { type FastLane, openFastLane } from './rtc'
import { ANY_QUEUE, type DummyOpts, type FoundMsg } from './socket'
import { PATCHES } from './patches'
import { SpecialPreview } from './preview'
import { TouchControls } from './touch'
import { ArenaScene, champColor, seatColors } from './scene'
import {
  type ArenaEvent,
  connect,
  type EndMsg,
  errorCode,
  type ErrorCode,
  type InputMsg,
  type LobbyMsg,
  send,
  type ServerMsg,
  type StartMsg,
  type StateMsg,
} from './socket'
import './arena.css'

// Gnar Fu (docs/arena.md): the lobby (your icon, the queue, the rooms to
// watch), then the match — the scene with a HUD over it — and the end.

const CHAMPIONS = ['Garen', 'Velkoz', 'Sivir', 'Teemo', 'Jinx', 'Kaisa'] as const
type Champ = (typeof CHAMPIONS)[number]
// The champion as a locale key (specials.*), Garen for anything unknown.
const champKey = (c: string): Champ => (CHAMPIONS.includes(c as Champ) ? (c as Champ) : 'Garen')
const DESKTOP = '(min-width: 768px) and (pointer: fine)'
const TOUCH = '(pointer: coarse)' // a phone or a tablet: the touch controls (touch.tsx)
const REDUCED_MOTION = '(prefers-reduced-motion: reduce)'
const KLEPTO_ICON = 'https://ddragon.leagueoflegends.com/cdn/img/perk-images/Styles/Inspiration/Kleptomancy/Kleptomancy.png'
const INPUT_HZ = 30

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

type Screen =
  | { kind: 'connecting' }
  | { kind: 'lost' }
  | { kind: 'replaced' } // another device of the same player took the seat
  | { kind: 'lobby'; lobby: LobbyMsg }
  | { kind: 'match'; start: StartMsg; lobby: LobbyMsg | null }
  | { kind: 'end'; start: StartMsg; end: EndMsg; lobby: LobbyMsg | null }

export default function ArenaPage() {
  const { t } = useTranslation('arena')
  const [me] = useMe()
  if (me.status === 'loading') return <Shell>{null}</Shell>
  if (me.status === 'signedOut')
    return (
      <Shell>
        <div className="arena__gate">
          <p>{t('gate.signedOut')}</p>
          <a className="btn btn--primary" href={SIGN_IN_URL} onClick={rememberSignInPage}>
            <DiscordMark />
            {t('signIn', { ns: 'auth' })}
          </a>
        </div>
      </Shell>
    )
  return <Arena />
}

function Shell({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation('arena')
  return (
    <main className="arena">
      <header className="arena__head">
        <p className="arena__tag">{t('tag')}</p>
        <h1 className="arena__title">
          {t('title')} <span className="arena__shout">{t('shout')}</span>
        </h1>
        <Link className="btn btn--ghost btn--sm arena__back" to={TAVERN_PATH}>
          {t('back')}
        </Link>
      </header>
      {children}
    </main>
  )
}

function Arena() {
  const { t, i18n } = useTranslation('arena')
  const n = (value: number) => formatNumber(value, i18n.language)
  const desktop = useMedia(DESKTOP)
  const touch = useMedia(TOUCH)
  const motion = !useMedia(REDUCED_MOTION)
  const ws = useRef<WebSocket | null>(null)
  const lane = useRef<FastLane | null>(null) // the match's data channel, once open
  const [fast, setFast] = useState(false) // the HUD says when the lane carries the match
  const [screen, setScreen] = useState<Screen>({ kind: 'connecting' })
  const [error, setError] = useState<ErrorCode | null>(null)
  // The ready check: the latest word on it, when that came (the clock
  // counts from there), whether this client said yes, and the clock's
  // full length for the bar.
  const [found, setFound] = useState<ReadyCheck | null>(null)
  const replaced = useRef(false) // the seat went to another device: the close that follows is not a loss
  const [champion, setChampion] = useState<string>(() => {
    try {
      return localStorage.getItem('arena.champion') ?? CHAMPIONS[0]
    } catch {
      return CHAMPIONS[0]
    }
  })
  const [attempt, setAttempt] = useState(0)
  const lobbyRef = useRef<LobbyMsg | null>(null)
  const sceneRef = useRef<ArenaScene | null>(null)
  const [state, setState] = useState<StateMsg | null>(null)
  const [feed, setFeed] = useState<string[]>([])
  const names = useRef(new Map<number, string>())

  // A feed line for an event, by the players' names.
  const line = useCallback(
    (e: ArenaEvent): string => {
      const name = (id?: number) => (id ? (names.current.get(id) ?? '') : '')
      switch (e.kind) {
        case 'kill':
          return e.by ? t('match.events.kill', { by: name(e.by), name: name(e.player) }) : t('match.events.zone', { name: name(e.player) })
        case 'fall':
          return e.by ? t('match.events.pushed', { by: name(e.by), name: name(e.player) }) : t('match.events.fall', { name: name(e.player) })
        case 'special':
          return t('match.events.special', { name: name(e.player) })
        case 'crab':
          return t('match.events.crab')
        case 'crabhit':
          return t('match.events.crabhit', { by: name(e.by) })
        case 'crabboom':
          return t('match.events.crabboom')
        case 'slip':
          return t('match.events.slip', { name: name(e.player) })
        case 'gate':
          return t('match.events.gate')
        case 'treasure':
          return t('match.events.treasure', { name: name(e.player) })
        case 'ball':
          return t('match.events.ball')
        case 'bolt':
          return ''
        case 'sudden':
          return t('match.events.sudden')
        default:
          return ''
      }
    },
    [t],
  )

  // The socket lives as long as the page; a drop shows the lost screen.
  useEffect(() => {
    const onMessage = (m: ServerMsg) => {
        switch (m.type) {
          case 'lobby':
            lobbyRef.current = m
            // A lobby without the match found: it fell through (a no, the
            // clock), or everyone said yes and the start follows.
            if (!m.found) setFound((f) => (f && f.accepted && m.queued === 0 ? f : null))
            // Each word on it restarts the clock from its seconds: kept from
            // the first, the clock ran down twice as fast and showed 0 while
            // the server still waited (the user, 2026-12-08: "quando alguém
            // não aceita, não cancela").
            else setFound((f) => (f ? { ...f, msg: m.found!, at: Date.now() } : { msg: m.found!, at: Date.now(), accepted: false, total: m.found!.seconds }))
            setScreen((s) => (s.kind === 'match' || s.kind === 'end' ? { ...s, lobby: m } : { kind: 'lobby', lobby: m }))
            break
          case 'found':
            setFound({ msg: m, at: Date.now(), accepted: false, total: m.seconds })
            break
          case 'start':
            setFound(null)
            names.current = new Map(m.players.map((p) => [p.id, p.id < 0 ? t('match.dummy') : p.nickname]))
            setFeed([])
            setState(null)
            setScreen({ kind: 'match', start: m, lobby: lobbyRef.current })
            break
          case 'seats':
            // The temple's comings and goings: the roster alone changes.
            for (const p of m.players) names.current.set(p.id, p.nickname)
            setScreen((s) => (s.kind === 'match' && s.start.room === m.room ? { ...s, start: { ...s.start, players: m.players } } : s))
            break
          case 'state':
            sceneRef.current?.push(m)
            setState(m)
            if (m.events) setFeed((f) => [...m.events!.map((e) => line(e)).filter(Boolean), ...f].slice(0, 4))
            break
          case 'end':
            // An end for another room than the one shown (a training's,
            // late, after the real match's start) changes nothing. A
            // training room's end shows nothing: the lobby.
            setScreen((s) =>
              s.kind !== 'match' || s.start.room !== m.room
                ? s
                : !m.training
                  ? { kind: 'end', start: s.start, end: m, lobby: s.lobby }
                  : lobbyRef.current
                    ? { kind: 'lobby', lobby: lobbyRef.current }
                    : s,
            )
            break
          case 'error':
            if (m.code === 'replaced') {
              // The seat went to another device: this socket is being
              // closed by the server; no "lost" screen for that.
              replaced.current = true
              setScreen({ kind: 'replaced' })
              break
            }
            setError(errorCode(m.code))
            break
        }
    }
    const socket = connect({ onMessage, onClose: () => setScreen((s) => (replaced.current ? s : { kind: 'lost' })) })
    socket.onopen = () => {
      send(socket, { type: 'hello', champion })
      lane.current = openFastLane(socket, onMessage, setFast) // the match's fast lane (docs/arena.md)
    }
    ws.current = socket
    return () => {
      ws.current = null
      lane.current?.close()
      lane.current = null
      socket.close(1000)
    }
    // The champion is sent on open; changes go through pickChampion.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [attempt, line])

  const retry = () => {
    replaced.current = false
    setScreen({ kind: 'connecting' })
    setAttempt((a) => a + 1)
  }

  const pickChampion = (c: string) => {
    setChampion(c)
    try {
      localStorage.setItem('arena.champion', c)
    } catch {
      // Not remembered; it only lasts this visit.
    }
    send(ws.current, { type: 'hello', champion: c })
  }

  const queue = (size: number, klepto: boolean, rengar: boolean) => {
    setError(null)
    send(ws.current, { type: 'queue', size, klepto, rengar })
  }
  const leave = () => send(ws.current, { type: 'leave' })
  const accept = () => {
    send(ws.current, { type: 'accept' })
    setFound((f) => (f ? { ...f, accepted: true } : f))
  }
  const decline = () => {
    send(ws.current, { type: 'leave' })
    setFound(null)
  }
  const train = () => {
    setError(null)
    send(ws.current, { type: 'train' })
  }
  const joinTemple = () => {
    setError(null)
    send(ws.current, { type: 'open' })
  }
  const watch = (room: number) => {
    setError(null)
    send(ws.current, { type: 'watch', room })
  }
  // One function for the match's input loop: a new one every render would
  // restart the loop's timer before it ever fired.
  const sendInput = useCallback((m: InputMsg) => {
    if (!lane.current?.send(m)) send(ws.current, m)
  }, [])
  const backToLobby = () => {
    send(ws.current, { type: 'leave' })
    const lobby = lobbyRef.current
    setScreen(lobby ? { kind: 'lobby', lobby } : { kind: 'connecting' })
  }

  if (screen.kind === 'connecting')
    return (
      <Shell>
        <p className="status-screen" role="status">
          {t('gate.offline')}
        </p>
      </Shell>
    )
  if (screen.kind === 'lost' || screen.kind === 'replaced')
    return (
      <Shell>
        <div className="arena__gate">
          <p role="alert">{screen.kind === 'replaced' ? t('gate.replaced') : t('gate.lost')}</p>
          <button className="btn btn--primary" type="button" onClick={retry}>
            {screen.kind === 'replaced' ? t('gate.takeBack') : t('gate.retry')}
          </button>
        </div>
      </Shell>
    )
  if (screen.kind === 'lobby')
    return (
      <Shell>
        <Lobby
          lobby={screen.lobby}
          champion={champion}
          error={error}
          onChampion={pickChampion}
          onQueue={queue}
          onLeave={leave}
          onWatch={watch}
          onTrain={train}
          onTemple={joinTemple}
        />
        {found && <Found found={found} onAccept={accept} onDecline={decline} />}
      </Shell>
    )

  const start = screen.start
  const mine = screen.lobby?.me?.id
  const playing = !start.watching && mine !== undefined && start.players.some((p) => p.id === mine)
  return (
    <main className="arena arena--match">
      <Match
        start={start}
        state={state}
        motion={motion}
        playing={playing && (desktop || touch)}
        touch={touch && !desktop}
        fast={fast}
        mine={mine}
        feed={feed}
        sceneRef={sceneRef}
        sendInput={sendInput}
        n={n}
      />
      {screen.kind === 'end' && (
        <div className="arena__end" role="dialog" aria-labelledby="arena-end-title">
          <h2 id="arena-end-title" className="arena__end-title">
            {screen.end.draw
              ? t('match.draw')
              : screen.end.winner === mine
                ? t('match.youWin', { n: n(screen.end.won) })
                : t('match.win', { name: start.players.find((p) => p.id === screen.end.winner)?.nickname ?? '', n: n(screen.end.won) })}
          </h2>
          <button className="btn btn--primary" type="button" onClick={backToLobby}>
            {t('match.again')}
          </button>
        </div>
      )}
      {start.training && !start.watching && (
        <TrainingPanel
          maps={start.maps ?? []}
          dummy={start.dummy ?? { throws: false, special: false, champion: 'Teemo' }}
          champion={champion}
          onDummy={(d) => send(ws.current, { type: 'dummy', dummy: d })}
          onChampion={pickChampion}
        />
      )}
      {(start.watching || start.training || start.open) && (
        <button className="btn btn--ghost btn--sm arena__stop" type="button" onClick={backToLobby}>
          {start.watching ? t('lobby.stopWatching') : start.open ? t('temple.leave') : t('lobby.stopTraining')}
        </button>
      )}
      {(start.training || start.watching || start.open) && screen.lobby?.queued ? <p className="arena__training-note">{t('match.trainingQueued')}</p> : null}
      {found && <Found found={found} onAccept={accept} onDecline={decline} />}
    </main>
  )
}

interface LobbyProps {
  lobby: LobbyMsg
  champion: string
  error: ErrorCode | null
  onChampion: (c: string) => void
  onQueue: (size: number, klepto: boolean, rengar: boolean) => void
  onLeave: () => void
  onWatch: (room: number) => void
  onTrain: () => void
  onTemple: () => void // into the Wuju Temple
}

const KEYS = ['move', 'aim', 'throw', 'recall', 'slash', 'dash', 'special', 'bounce', 'touch'] as const
const TEMPLE_SEATS = 10 // arena.OpenRoomSize

// Training's panel (the user, 2026-12-07: "ativar ou desativar o boneco
// soltar ult e boomerang", "escolher qual personagem, tanto quem tá
// treinando quanto o boneco"): the trainee's icon, the dummy's icon, and
// whether the dummy throws and uses its Q.
function TrainingPanel({
  maps,
  dummy,
  champion,
  onDummy,
  onChampion,
}: {
  maps: string[]
  dummy: DummyOpts
  champion: string
  onDummy: (d: DummyOpts) => void
  onChampion: (c: string) => void
}) {
  const { t } = useTranslation('arena')
  const [open, setOpen] = useState(false)
  // The switches are the panel's own copy: the server echoes the dummy's
  // options only on a new start (an icon or map change), so a bare toggle
  // showed no tick (the user, 2026-12-07: "o botão funciona mas não muda").
  const [opts, setOpts] = useState(dummy)
  const [echoed, setEchoed] = useState(dummy)
  if (dummy !== echoed) {
    setEchoed(dummy)
    setOpts(dummy)
  }
  const change = (d: DummyOpts) => {
    setOpts(d)
    onDummy(d)
  }
  const picker = (value: string, onPick: (c: string) => void, label: string) => (
    <div className="arena__icons arena__icons--small" role="group" aria-label={label}>
      {CHAMPIONS.map((c) => (
        <button key={c} type="button" className="arena__icon" aria-pressed={value === c} style={{ '--champ': champColor(c) } as React.CSSProperties} onClick={() => onPick(c)} aria-label={c}>
          <img src={championIcon(c)} alt="" loading="lazy" />
        </button>
      ))}
    </div>
  )
  return (
    <div className="arena__training-panel">
      <button className="btn btn--ghost btn--sm" type="button" aria-expanded={open} onClick={() => setOpen((o) => !o)}>
        {t('training.panel')}
      </button>
      {open && (
        <div className="arena__training-body">
          {maps.length > 0 && (
            <label className="field">
              <span className="arena__training-label">{t('training.map')}</span>
              <select className="input" value={opts.map ?? ''} onChange={(e) => change({ ...opts, map: e.target.value })}>
                {maps.map((m) => (
                  <option key={m} value={m}>
                    {m}
                  </option>
                ))}
              </select>
            </label>
          )}
          <p className="arena__training-label">{t('training.me')}</p>
          {picker(champion, onChampion, t('training.me'))}
          <p className="arena__training-label">{t('training.dummy')}</p>
          {picker(opts.champion, (c) => change({ ...opts, champion: c }), t('training.dummy'))}
          <label className="arena__training-check">
            <input type="checkbox" checked={opts.throws} onChange={(e) => change({ ...opts, throws: e.target.checked })} />
            {t('training.throws')}
          </label>
          <label className="arena__training-check">
            <input type="checkbox" checked={opts.special} onChange={(e) => change({ ...opts, special: e.target.checked })} />
            {t('training.special')}
          </label>
        </div>
      )}
    </div>
  )
}

// A button at the top of the stage that puts the match full screen (and
// tries to lock the phone sideways); hidden where the browser has no
// fullscreen (iPhone Safari).
function Fullscreen({ host }: { host: React.RefObject<HTMLDivElement | null> }) {
  const { t } = useTranslation('arena')
  const [full, setFull] = useState(false)
  useEffect(() => {
    const sync = () => setFull(!!document.fullscreenElement)
    document.addEventListener('fullscreenchange', sync)
    return () => document.removeEventListener('fullscreenchange', sync)
  }, [])
  if (typeof document === 'undefined' || !document.fullscreenEnabled) return null
  const toggle = async () => {
    try {
      if (document.fullscreenElement) {
        await document.exitFullscreen()
        return
      }
      await (host.current ?? document.documentElement).requestFullscreen()
      const orientation = screen.orientation as ScreenOrientation & { lock?: (o: string) => Promise<void> }
      await orientation.lock?.('landscape').catch(() => {})
    } catch {
      // The browser said no: the page stays as it is.
    }
  }
  return (
    <button type="button" className="btn btn--ghost btn--sm arena__full" onClick={toggle} aria-pressed={full}>
      {full ? t('touch.exitFull') : t('touch.full')}
    </button>
  )
}

// A hint, on a phone held upright, to turn it sideways: a little phone
// that rotates (still under reduced motion).
function Rotate() {
  const { t } = useTranslation('arena')
  const portrait = useMedia('(orientation: portrait)')
  if (!portrait) return null
  return (
    <div className="arena__rotate" role="status">
      <span className="arena__rotate-phone" aria-hidden="true" />
      {t('touch.rotate')}
    </div>
  )
}

// The patch notes (docs/arena.md, Patch notes): one patch a page, the
// newest first (the user, 2026-12-08: "paginação do mais recente pro mais
// antigo"; ?patch=<version>, none for the newest); each note a hero, a
// kind chip and the words.
const KIND_CHIP = { buff: 'chip--success', nerf: 'chip--danger', new: 'chip--gold', change: '' } as const

function PatchNotes() {
  const { t, i18n } = useTranslation('arena')
  const [params, setParams] = useSearchParams()
  const block = (p: (typeof PATCHES)[number]) => (
    <>
      <ul className="arena__patch-notes">
        {p.notes.map((note, i) => (
          <li key={i} className="arena__patch-note">
            {note.hero === 'all' ? (
              <span className="arena__patch-all" aria-hidden="true">
                ★
              </span>
            ) : (
              <img className="arena__patch-hero" src={championIcon(note.hero)} alt={note.hero} />
            )}
            <span className={`chip ${KIND_CHIP[note.kind]}`}>{t(`patches.kinds.${note.kind}`)}</span>
            <span className="arena__patch-text">
              {note.hero === 'all' && <strong>{t('patches.all')}: </strong>}
              {t(`patches.${p.version}.notes.${i}` as 'patches.title')}
            </span>
          </li>
        ))}
      </ul>
    </>
  )
  const at = Math.max(0, PATCHES.findIndex((p) => p.version === params.get('patch')))
  const patch = PATCHES[at]
  const go = (i: number) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev)
      if (i === 0) next.delete('patch')
      else next.set('patch', PATCHES[i].version)
      return next
    })
  const n = (v: number) => formatNumber(v, i18n.language)
  return (
    <div>
      <h2 id="arena-patches-title" className="sr-only">
        {t('patches.title')}
      </h2>
      <p className="arena__patch-head">
        <strong>{t('patches.patch', { version: patch.version })}</strong> <span>{formatDay(patch.date, i18n.language)}</span>
      </p>
      {block(patch)}
      {PATCHES.length > 1 && (
        <nav className="arena__patch-pager" aria-label={t('patches.pager')}>
          <button type="button" className="btn btn--ghost btn--sm" disabled={at === 0} onClick={() => go(at - 1)}>
            <Icon name="chevron-left" />
            {t('patches.newer')}
          </button>
          <span className="arena__patch-page">{t('patches.page', { n: n(at + 1), total: n(PATCHES.length) })}</span>
          <button type="button" className="btn btn--ghost btn--sm" disabled={at === PATCHES.length - 1} onClick={() => go(at + 1)}>
            {t('patches.older')}
            <Icon name="chevron-right" />
          </button>
        </nav>
      )}
    </div>
  )
}

// The ready check (docs/arena.md, Rooms and queues): the players found,
// how many said yes, a clock counting down, Accept and Decline.
interface ReadyCheck {
  msg: FoundMsg
  at: number // when msg came: msg.seconds count from here
  accepted: boolean
  total: number // the clock's full length, for the bar
}

function Found({ found, onAccept, onDecline }: { found: ReadyCheck; onAccept: () => void; onDecline: () => void }) {
  const { t, i18n } = useTranslation('arena')
  const n = (value: number) => formatNumber(value, i18n.language)
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 250)
    return () => window.clearInterval(timer)
  }, [])
  const left = Math.max(0, Math.ceil(found.msg.seconds - (now - found.at) / 1000))
  return (
    <div className="arena__found" role="dialog" aria-labelledby="arena-found-title" aria-modal="true">
      <div className="arena__found-card">
        <h2 id="arena-found-title" className="arena__found-title">
          {t('found.title')}
        </h2>
        <p className="arena__aside">{t('found.lead', { n: n(found.msg.size) })}</p>
        <ul className="arena__found-players">
          {found.msg.players.map((p) => (
            <li key={p.id} style={{ '--champ': seatColors(found.msg.players).get(p.id) } as React.CSSProperties}>
              <img src={championIcon(p.champion)} alt="" />
              {p.nickname}
            </li>
          ))}
        </ul>
        <p className="arena__found-clock" role="status">
          {found.accepted ? t('found.waiting', { a: n(found.msg.accepted), n: n(found.msg.size) }) : t('found.left', { s: n(left) })}
        </p>
        <div className="arena__found-bar" aria-hidden="true" style={{ '--left': found.total > 0 ? left / found.total : 0 } as React.CSSProperties} />
        {!found.accepted && (
          <div className="arena__queue">
            <button className="btn btn--primary" type="button" onClick={onAccept}>
              {t('found.accept')}
            </button>
            <button className="btn btn--ghost" type="button" onClick={onDecline}>
              {t('found.decline')}
            </button>
          </div>
        )}
      </div>
    </div>
  )
}

// No seat (docs/tavern.md, Access): register when the tavern is closed,
// ask under approval, wait while pending; a rejected guest only watches.
// The socket seats a guest on its own when the tavern is open.
function SeatNotice() {
  const { t } = useTranslation('arena')
  const { access, busy, failed, request } = useTavernSeat()
  const mode = access?.mode ?? 'closed'
  const status = access?.status ?? 'none'
  const key = status === 'rejected' ? 'rejected' : status === 'pending' ? 'pending' : mode === 'approval' ? 'ask' : 'register'
  return (
    <div className="notice notice--warning arena__register" role="group" aria-label={t(`gate.${key}Title`)}>
      <strong className="notice__title">{t(`gate.${key}Title`)}</strong>
      <p>{t(`gate.${key}`)}</p>
      {key === 'register' && (
        <Link className="btn btn--primary btn--sm" to={JOIN_PATH}>
          {t('gate.registerButton')}
        </Link>
      )}
      {key === 'ask' && (
        <button className="btn btn--primary btn--sm" type="button" disabled={busy} onClick={() => void request()}>
          {t('gate.askButton')}
        </button>
      )}
      {key === 'pending' && (
        <button className="btn btn--ghost btn--sm" type="button" onClick={() => location.reload()}>
          {t('gate.pendingButton')}
        </button>
      )}
      {failed && (
        <p className="panel-status panel-status--error" role="alert">
          {t('errors.internal')}
        </p>
      )}
    </div>
  )
}

function Lobby({ lobby, champion, error, onChampion, onQueue, onLeave, onWatch, onTrain, onTemple }: LobbyProps) {
  const { t, i18n } = useTranslation('arena')
  const n = (value: number) => formatNumber(value, i18n.language)
  const canPlay = !!lobby.me // a phone plays too, with the touch controls (2026-12-07)
  const temple = lobby.rooms.find((r) => r.open) // the Wuju Temple, always listed first
  const matches = lobby.rooms.filter((r) => !r.open)
  const [picked, setPicked] = useState(2) // the queue's size, or ANY_QUEUE
  const [params, setParams] = useSearchParams()
  const board = params.get('aba') === 'patch-notes' ? 'patches' : 'ranking'
  // Waiting in a queue, the seats show that one; otherwise the picked one.
  // "Any" shows the smallest queue, the one it would fill first.
  const shown = lobby.queued || picked
  const anyWaiting = lobby.queues.find((q) => q.size === ANY_QUEUE)?.waiting ?? []
  // "Any" shows the four seats it could fill (the user, 2026-12-07: "não
  // mostra só 2 slots"), with whoever waits for any; a sized queue its own.
  const queue = lobby.queues.find((q) => q.size === shown)
  const size = shown === ANY_QUEUE ? 4 : (queue?.size ?? 2)
  const waiting = (shown === ANY_QUEUE ? anyWaiting : [...(queue?.waiting ?? []), ...anyWaiting]).slice(0, size)
  const [klepto, setKlepto] = useState(false) // the way in picked on the play card
  const [rengar, setRengar] = useState(false) // Rengar's passive on top
  const stake = (klepto ? lobby.money.kleptoStake : 0) + (rengar ? lobby.money.rengarStake : 0)
  const money = lobby.money
  const slots = (
    <div className="arena__slots">
      <span className="arena__seats" aria-hidden="true">
        {Array.from({ length: size }, (_, i) => {
          const seat = waiting[i]
          return seat ? (
            <span key={seat.id} className="arena__seat" style={{ '--champ': champColor(seat.champion) } as React.CSSProperties}>
              <img src={championIcon(seat.champion)} alt="" />
            </span>
          ) : (
            <span key={`empty-${i}`} className="arena__seat arena__seat--empty" />
          )
        })}
      </span>
      <span className="arena__aside">
        {t('lobby.waiting', { count: waiting.length, size, names: waiting.map((w) => w.nickname + (w.klepto ? ' ✦' : '') + (w.rengar ? ' 🐾' : '')).join(', ') })}
      </span>
    </div>
  )
  return (
    <div className="arena__lobby">
      <p className="arena__lead">{t('lead', { prize: n(money.prize) })}</p>
      {!lobby.me && <SeatNotice />}

      <div className="arena__grid">
      <div className="arena__main">
      <section className="arena__play" aria-labelledby="arena-play-title">
        <h2 id="arena-play-title" className="arena__play-prize">
          <strong>{t('lobby.prize', { n: n(money.prize) })}</strong> {t('lobby.prizeLine')}
        </h2>
        {lobby.balance !== undefined && <p className="arena__balance">{t('lobby.balance', { n: n(lobby.balance) })}</p>}
        {canPlay && !lobby.queued && (
          <>
            <div className="arena__sizes">
              <span className="arena__section-title">{t('lobby.sizeTitle')}</span>
              <div className="segmented segmented--scroll" role="group" aria-label={t('lobby.sizeTitle')}>
                {[2, 3, 4, ANY_QUEUE].map((s) => (
                  <button key={s} type="button" className="segmented__option" aria-pressed={picked === s} onClick={() => setPicked(s)}>
                    {s === ANY_QUEUE ? t('lobby.sizeAny') : t('lobby.sizeN', { n: n(s) })}
                  </button>
                ))}
              </div>
            </div>
            <fieldset className="arena__modes">
              <legend className="arena__section-title">{t('lobby.modeTitle')}</legend>
              <label className="arena__mode">
                <input className="arena__mode-input" type="radio" name="arena-mode" checked={!klepto} onChange={() => setKlepto(false)} />
                <span className="arena__mode-name">{t('lobby.modeFree')}</span>
                <span className="arena__mode-hint">{t('lobby.modeFreeHint', { prize: n(money.prize) })}</span>
                <span className="arena__mode-mark" aria-hidden="true" />
              </label>
              <label className="arena__mode">
                <input className="arena__mode-input" type="radio" name="arena-mode" checked={klepto} onChange={() => setKlepto(true)} />
                <span className="arena__mode-name">
                  <img src={KLEPTO_ICON} alt="" />
                  {t('lobby.modeKlepto')}
                </span>
                <span className="arena__mode-hint">{t('lobby.modeKleptoHint', { stake: n(money.kleptoStake), prize: n(money.kleptoPrize) })}</span>
                <span className="arena__mode-mark" aria-hidden="true" />
              </label>
            </fieldset>
            <label className="arena__mode arena__mode--extra">
              <input className="arena__mode-input" type="checkbox" checked={rengar} onChange={(e) => setRengar(e.target.checked)} />
              <span className="arena__mode-name">
                <img src={championIcon('Rengar')} alt="" />
                {t('lobby.modeRengar')}
              </span>
              <span className="arena__mode-hint">{t('lobby.modeRengarHint', { stake: n(money.rengarStake), kill: n(money.rengarKill) })}</span>
              <span className="arena__mode-mark arena__mode-mark--check" aria-hidden="true" />
            </label>
            <button
              className="btn btn--primary arena__join"
              type="button"
              disabled={stake > (lobby.balance ?? 0)}
              aria-describedby={stake > (lobby.balance ?? 0) ? 'arena-short' : undefined}
              onClick={() => onQueue(picked, klepto, rengar)}
            >
              {stake > 0 ? t('lobby.joinStake', { stake: n(stake) }) : t('lobby.join')}
              <Icon name="chevron-right" />
            </button>
            {stake > (lobby.balance ?? 0) && (
              <p id="arena-short" className="notice notice--warning">
                {t('lobby.short', { stake: n(stake), balance: n(lobby.balance ?? 0) })}
              </p>
            )}
          </>
        )}
        {canPlay && !!lobby.queued && (
          <p className="arena__searching" role="status">
            <span className="arena__pulse" aria-hidden="true" />
            {t('lobby.searching')}
          </p>
        )}
        {slots}
        {canPlay && !!lobby.queued && (
          <div className="arena__queue">
            <button className="btn btn--primary" type="button" onClick={onTrain}>
              {t('lobby.trainWhileWaiting')}
            </button>
            <button className="btn btn--ghost" type="button" onClick={onLeave}>
              {t('lobby.leave')}
            </button>
          </div>
        )}
        {error && (
          <p className="panel-status panel-status--error" role="alert">
            {t(`errors.${error}`, { stake: n(money.kleptoStake) })}
          </p>
        )}
      </section>

      {canPlay && (
        <section className="arena__section" aria-labelledby="arena-icon-title">
          <h2 id="arena-icon-title" className="arena__section-title">
            {t('lobby.champion')} <span className="arena__picked">{champion}</span>
          </h2>
          <div className="arena__special-row">
            <SpecialPreview key={champion} champion={champKey(champion)} />
            <p className="arena__aside">
              <strong>{t(`specials.${champKey(champion)}.name`)}</strong> — {t(`specials.${champKey(champion)}.does`)}
            </p>
          </div>
          {lobby.heroes?.[champion] && (
            <dl className="arena__stats">
              <div>
                <dt>{t('lobby.stats.speed')}</dt>
                <dd>{t('lobby.stats.speedValue', { n: n(lobby.heroes[champion].speed) })}</dd>
              </div>
              <div>
                <dt>{t('lobby.stats.dash')}</dt>
                <dd>{t('lobby.stats.dashValue', { n: n(lobby.heroes[champion].dash) })}</dd>
              </div>
            </dl>
          )}
          <div className="arena__icons" role="group" aria-label={t('lobby.champion')}>
            {CHAMPIONS.map((c) => (
              <button
                key={c}
                type="button"
                className="arena__icon"
                aria-pressed={champion === c}
                style={{ '--champ': champColor(c) } as React.CSSProperties}
                onClick={() => onChampion(c)}
                aria-label={c}
              >
                <img src={championIcon(c)} alt="" loading="lazy" />
              </button>
            ))}
          </div>
        </section>
      )}

      {canPlay && !lobby.queued && (
        <section className="arena__section" aria-labelledby="arena-train-title">
          <h2 id="arena-train-title" className="arena__section-title">
            {t('lobby.training')}
          </h2>
          <p className="arena__aside">{t('lobby.trainingHint')}</p>
          <button className="btn btn--ghost" type="button" onClick={onTrain}>
            {t('lobby.train')}
          </button>
        </section>
      )}
      </div>

      <aside className="arena__side">
      {/* The ranking and the patch notes share one place, a tab each
          (?aba=patch-notes; the user, 2026-12-07). */}
      <section className="arena__section arena__board" aria-label={t('lobby.tabs.label')}>
        <div className="segmented segmented--fill" role="group" aria-label={t('lobby.tabs.label')}>
          {(['ranking', 'patches'] as const).map((k) => (
            <button key={k} type="button" className="segmented__option" aria-pressed={board === k} onClick={() => setParams(k === 'ranking' ? {} : { aba: 'patch-notes' })}>
              {t(`lobby.tabs.${k}`)}
            </button>
          ))}
        </div>
      {board === 'patches' ? (
        <PatchNotes />
      ) : (
      <div>
        <h2 id="arena-rank-title" className="arena__section-title">
          {t('lobby.ranking')}
        </h2>
        {lobby.ranking.length === 0 ? (
          <p className="arena__aside">{t('lobby.noRanking')}</p>
        ) : (
          <div className="arena__rank-scroll">
            <table className="table arena__rank">
              <caption className="sr-only">{t('lobby.rankingCaption')}</caption>
              <thead>
                <tr>
                  <th scope="col">#</th>
                  <th scope="col" className="table__start">
                    {t('lobby.rank.player')}
                  </th>
                  <th scope="col">{t('lobby.rank.wins')}</th>
                  <th scope="col">{t('lobby.rank.losses')}</th>
                  <th scope="col">{t('lobby.rank.kills')}</th>
                  <th scope="col">{t('lobby.rank.won')}</th>
                  <th scope="col">{t('lobby.rank.lost')}</th>
                </tr>
              </thead>
              <tbody>
                {lobby.ranking.map((r, i) => (
                  <tr key={r.playerId} className={r.playerId === lobby.me?.id ? 'arena__rank-me' : undefined}>
                    <td>{n(i + 1)}</td>
                    <th scope="row">{r.nickname}</th>
                    <td>{n(r.wins)}</td>
                    <td>{n(r.losses)}</td>
                    <td>{n(r.kills)}</td>
                    <td className="arena__rank-won">{n(r.won)}</td>
                    <td className="arena__rank-lost">{n(r.lost)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
      )}
      </section>

      <section className="arena__section" aria-labelledby="arena-rooms-title">
        <h2 id="arena-rooms-title" className="arena__section-title">
          {t('lobby.rooms')}
        </h2>
        {temple && (
          <div className="arena__temple" aria-labelledby="arena-temple-title">
            <p className="arena__temple-kicker">{t('temple.kicker')}</p>
            <h3 id="arena-temple-title" className="arena__temple-title">
              {t('temple.title')}
            </h3>
            <p className="arena__aside">{t('temple.pitch', { max: n(TEMPLE_SEATS) })}</p>
            <p className="arena__room-players">
              {temple.players.length === 0 ? (
                <span className="arena__aside">{t('temple.empty')}</span>
              ) : (
                temple.players.map((p) => (
                  <span key={p.id} className="arena__room-player">
                    <img src={championIcon(p.champion)} alt="" />
                    {p.nickname}
                  </span>
                ))
              )}
            </p>
            <div className="arena__queue">
              {canPlay && (
                <button className="btn btn--primary" type="button" onClick={onTemple} disabled={temple.players.length >= TEMPLE_SEATS}>
                  {t('temple.train')}
                </button>
              )}
              <button className="btn btn--ghost" type="button" onClick={() => onWatch(temple.id)}>
                {t('temple.watch')}
              </button>
              <span className="arena__aside">{t('temple.seats', { n: n(temple.players.length), max: n(TEMPLE_SEATS) })}</span>
            </div>
          </div>
        )}
        {matches.length === 0 ? (
          <p className="arena__aside">{t('lobby.noRooms')}</p>
        ) : (
          <ul className="arena__rooms">
            {matches.map((room) => (
              <li key={room.id} className="arena__room">
                <span className="chip chip--success">{t('lobby.live')}</span>
                <span className="arena__room-name">
                  {t('lobby.room', { id: room.id })} · {room.map}
                </span>
                <span className="arena__room-players">
                  {room.players.map((p) => (
                    <span key={p.id} className="arena__room-player">
                      <img src={championIcon(p.champion)} alt="" />
                      {p.nickname}
                      {p.klepto && <img className="arena__klepto-mark" src={KLEPTO_ICON} alt="Kleptomancy" />}
                      {p.rengar && <img className="arena__klepto-mark" src={championIcon('Rengar')} alt="Rengar" />}
                    </span>
                  ))}
                </span>
                <span className="arena__room-left" data-sudden={room.phase === 'sudden' || undefined}>
                  {room.phase === 'sudden' ? t('lobby.sudden') : t('lobby.left', { s: room.left })}
                </span>
                <button className="btn btn--ghost btn--sm" type="button" onClick={() => onWatch(room.id)}>
                  {t('lobby.watch')}
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="arena__section" aria-labelledby="arena-controls-title">
        <h2 id="arena-controls-title" className="arena__section-title">
          {t('lobby.controls')}
        </h2>
        <dl className="arena__keys">
          {KEYS.map((k) => (
            <div key={k} className="arena__key">
              <dt>
                {t(`lobby.keys.${k}.key`)
                  .split(' / ')
                  .map((key, i) => (
                    <span key={key}>
                      {i > 0 && ' / '}
                      <kbd className="kbd">{key}</kbd>
                    </span>
                  ))}
              </dt>
              <dd>{t(`lobby.keys.${k}.does`)}</dd>
            </div>
          ))}
        </dl>
      </section>
      </aside>
      </div>
    </div>
  )
}

interface MatchProps {
  start: StartMsg
  state: StateMsg | null
  motion: boolean
  playing: boolean
  touch: boolean // on a phone: the sticks and buttons over the stage
  fast: boolean // the WebRTC lane is open
  mine: number | undefined
  feed: string[]
  sceneRef: React.MutableRefObject<ArenaScene | null>
  sendInput: (m: InputMsg) => void
  n: (v: number) => string
}

// The scene and the HUD; the input loop runs here while playing.
function Match({ start, state, motion, playing, touch, fast, mine, feed, sceneRef, sendInput, n }: MatchProps) {
  const { t } = useTranslation('arena')
  const host = useRef<HTMLDivElement>(null)
  const keys = useRef(new Set<string>())
  const aim = useRef<[number, number]>([1, 0])
  const pressed = useRef({ throw: false, dash: false, slash: false, special: false })
  const recalling = useRef(false) // the recall held: the middle button, or the left one empty-handed
  const stick = useRef<[number, number]>([0, 0]) // the touch move stick
  const holding = useRef(false)

  // The viewer (whose shrooms show, who hides from whom): kept in a ref
  // so a rebuilt scene (a start re-sent: the temple, a new icon) starts
  // with it instead of seeing everything (the user, 2026-12-07: "consigo
  // ver seu shield enquanto invi").
  const viewer = useRef<number | undefined>(undefined)
  useEffect(() => {
    viewer.current = playing ? mine : undefined
  }, [playing, mine])
  useEffect(() => {
    if (!host.current) return
    let scene: ArenaScene
    try {
      scene = new ArenaScene(host.current, start, motion)
    } catch (err) {
      console.error(err)
      return
    }
    scene.viewer = viewer.current
    sceneRef.current = scene
    return () => {
      scene.dispose()
      sceneRef.current = null
    }
  }, [start, motion, sceneRef])

  // Input: keys held, the mouse aiming from the player's position, the
  // buttons as presses; sent 30 times a second while playing.
  const onPointer = useCallback(
    (event: React.PointerEvent) => {
      const scene = sceneRef.current
      if (!scene || mine === undefined) return
      const at = scene.pick(event.clientX, event.clientY)
      const me = scene.positionOf(mine)
      if (at && me) aim.current = [at[0] - me[0], at[1] - me[1]]
    },
    [sceneRef, mine],
  )
  useEffect(() => {
    if (!playing) return
    const down = (e: KeyboardEvent) => {
      if (e.repeat) return
      keys.current.add(e.key.toLowerCase())
      // Space (or Shift) dashes (the user, 2026-12-07: "o dash no espaço").
      if (e.key === ' ' || e.key === 'Shift') {
        pressed.current.dash = true
        e.preventDefault()
      }
      if (e.key.toLowerCase() === 'f' || e.key.toLowerCase() === 'e') pressed.current.slash = true
      if (e.key.toLowerCase() === 'q') pressed.current.special = true // the champion's special
    }
    const up = (e: KeyboardEvent) => keys.current.delete(e.key.toLowerCase())
    // The left or middle button released anywhere: the recall's click ends.
    const release = (e: PointerEvent) => {
      if (e.pointerType === 'touch') return // the sticks (touch.tsx) handle their own fingers
      if (e.button === 0 || e.button === 1) recalling.current = false
    }
    // The right button slashes on mousedown, on the window: with another
    // button already held a pointerdown never fires for it (the user,
    // 2026-12-09: "o clique do botão direito às vezes buga"), and no
    // context menu opens mid-match wherever the pointer is.
    const rightDown = (e: MouseEvent) => {
      if (e.button === 2) pressed.current.slash = true
    }
    const noMenu = (e: MouseEvent) => e.preventDefault()
    window.addEventListener('mousedown', rightDown)
    window.addEventListener('contextmenu', noMenu)
    window.addEventListener('keydown', down)
    window.addEventListener('keyup', up)
    window.addEventListener('pointerup', release)
    window.addEventListener('pointercancel', release)
    let seq = 0
    const timer = window.setInterval(() => {
      const k = keys.current
      const move: [number, number] = [
        (k.has('d') || k.has('arrowright') ? 1 : 0) - (k.has('a') || k.has('arrowleft') ? 1 : 0) + stick.current[0],
        (k.has('w') || k.has('arrowup') ? 1 : 0) - (k.has('s') || k.has('arrowdown') ? 1 : 0) + stick.current[1],
      ]
      const p = pressed.current
      sendInput({
        type: 'input',
        seq: ++seq,
        move,
        aim: aim.current,
        throw: p.throw || undefined,
        recall: recalling.current || undefined,
        dash: p.dash || undefined,
        slash: p.slash || undefined,
        special: p.special || undefined,
      })
      pressed.current = { throw: false, dash: false, slash: false, special: false }
    }, 1000 / INPUT_HZ)
    return () => {
      window.removeEventListener('mousedown', rightDown)
      window.removeEventListener('contextmenu', noMenu)
      window.removeEventListener('keydown', down)
      window.removeEventListener('keyup', up)
      window.removeEventListener('pointerup', release)
      window.removeEventListener('pointercancel', release)
      window.clearInterval(timer)
      recalling.current = false
    }
  }, [playing, sendInput])

  // A player sees their own shrooms alone; a watcher sees them all.
  useEffect(() => {
    if (sceneRef.current) sceneRef.current.viewer = playing ? mine : undefined
  }, [sceneRef, playing, mine, start])
  const me = state?.players.find((p) => p.id === mine)
  const champion = start.players.find((p) => p.id === mine)?.champion ?? 'Garen'
  const inHand = !!me?.holding
  useEffect(() => {
    holding.current = inHand
  }, [inHand])
  const left = Math.ceil(state?.left ?? 60)
  return (
    <div
      className="arena__stage"
      ref={host}
      data-touch={touch || undefined}
      onPointerMove={touch ? undefined : onPointer}
      onPointerDown={(e) => {
        if (!playing || touch) return // on a phone the sticks aim and throw (touch.tsx)
        onPointer(e)
        // Left: in hand it throws at once (patch 1.2: no charge);
        // empty-handed it calls the boomerang back, like the middle button.
        if (e.button === 0) {
          if (holding.current) pressed.current.throw = true
          else recalling.current = true
        }
        if (e.button === 1) recalling.current = true
      }}
      onContextMenu={(e) => e.preventDefault()}
    >
      {touch && <Fullscreen host={host} />}
      {touch && playing && <Rotate />}
      {/* The map's name, big, as the match starts, then gone (the user,
          2026-12-08); the HUD names it for screen readers. */}
      <p className="arena__map-intro" key={`${start.room}-${start.map}`} aria-hidden="true">
        {start.map}
      </p>
      <div className="arena__hud" aria-live="polite">
        {!start.open && <p className="arena__map">{start.map}</p>}
        <div className="arena__clock" data-sudden={state?.phase === 'sudden' || undefined}>
          {start.training || start.open ? (
            start.open ? t('temple.clock') : t('match.training')
          ) : (
            <>
              {state?.phase === 'sudden' ? t('match.sudden') : null} <span className="arena__clock-value">{t('match.left', { s: left })}</span>
            </>
          )}
        </div>
        <ul className="arena__scores">
          {start.players.map((p, _, all) => {
            const ps = state?.players.find((q) => q.id === p.id)
            return (
              <li key={p.id} className="arena__score" data-dead={ps && !ps.alive ? '' : undefined} style={{ '--champ': seatColors(all).get(p.id) } as React.CSSProperties}>
                <img src={championIcon(p.champion)} alt="" />
                <span>
                  {p.id < 0 ? t('match.dummy') : p.nickname}
                  {p.id === mine && ` (${t('match.you')})`}
                  {p.klepto && <img className="arena__klepto-mark" src={KLEPTO_ICON} alt="Kleptomancy" />}
                  {p.rengar && <img className="arena__klepto-mark" src={championIcon('Rengar')} alt="Rengar" />}
                </span>
                <span className="arena__score-kills">{ps && !ps.alive ? t('match.dead') : t('match.kills', { n: n(ps?.kills ?? 0) })}</span>
                {ps?.alive && (
                  <span className="arena__score-boom" data-held={ps.holding || undefined} role="img" aria-label={ps.holding ? t('match.holding') : t('match.thrown')}>
                    ✦
                  </span>
                )}
              </li>
            )
          })}
        </ul>
        {feed.length > 0 && (
          <ul className="arena__feed">
            {feed.map((f, i) => (
              <li key={`${i}-${f}`}>{f}</li>
            ))}
          </ul>
        )}
        {start.watching && <p className="arena__watching">{t('match.watching', { id: start.room })}</p>}
        {fast && <p className="arena__watching arena__lane">{t('match.fastLane')}</p>}
        {me && !me.alive && <p className="arena__watching">{t('match.dead')}</p>}
        {me?.alive && (
          <p className="arena__boom-state" data-held={me.holding || undefined}>
            {me.holding ? t('match.holding') : t('match.thrownHint')}
          </p>
        )}
        {me?.alive && (
          <p className="arena__dash" data-ready={!(me.cooldown ?? 0) || undefined} style={{ '--left': me.cooldown ?? 0 } as React.CSSProperties}>
            <span className="arena__dash-bar" aria-hidden="true" />
            {(me.cooldown ?? 0) > 0 ? t('match.dashWait') : t('match.dashReady')}
          </p>
        )}
        {me?.alive && (
          <p className="arena__dash arena__special" data-ready={((start.training || start.open || me.specials > 0) && !(me.specialCd ?? 0)) || undefined} style={{ '--left': me.specialCd ?? 0 } as React.CSSProperties}>
            <span className="arena__dash-bar" aria-hidden="true" />
            {start.training || start.open
              ? (me.specialCd ?? 0) > 0
                ? t('match.specialWaitFree')
                : t('match.specialReadyFree', { what: t(`specials.${champKey(champion)}.name`) })
              : me.specials === 0
                ? t('match.specialSpent')
                : (me.specialCd ?? 0) > 0
                  ? t('match.specialWait', { n: n(me.specials) })
                  : t('match.specialReady', { n: n(me.specials), what: t(`specials.${champKey(champion)}.name`) })}
          </p>
        )}
      </div>
      {touch && playing && (
        <TouchControls
          onMove={(x, y) => {
            stick.current = [x, y]
          }}
          onAimStart={() => {
            // The aim stick held: aiming with the boomerang in hand (it goes
            // on release), a recall without.
            if (!holding.current) recalling.current = true
          }}
          onAim={(x, y) => {
            if (x !== 0 || y !== 0) aim.current = [x, y]
          }}
          onAimEnd={() => {
            if (holding.current) pressed.current.throw = true
            recalling.current = false
          }}
          onDash={() => {
            pressed.current.dash = true
          }}
          onSlash={() => {
            pressed.current.slash = true
          }}
          onSpecial={() => {
            pressed.current.special = true
          }}
        />
      )}
    </div>
  )
}

