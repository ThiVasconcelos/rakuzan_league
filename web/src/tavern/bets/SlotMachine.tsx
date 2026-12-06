import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Icon } from '../../components/Icon'
import { formatNumber } from '../../format'
import { championIcon } from '../../players/card'
import { readFlag, writeFlag } from '../progress'
import { afterSpin, errorOf, type Prize, type Spin, spinSlot, type Symbol, type Table } from './api'
import { play } from './sounds'

// The slot machine — "o jogo do Regarzinho" (docs/tavern.md, Slot
// machine; design-manual → System window, Slot machine). The server draws
// the spin; the screen only shows it: three reels roll and stop one by
// one on the faces the server sent, a near miss holds the last reel a
// beat longer, then the lights say what it paid. Sounds are synthesized
// and off until turned on; under reduced motion the reels just show the
// result.

// The faces around a reel, in the order they roll past (bets.reelOrder).
const ORDER: Symbol[] = ['velkoz', 'teemo', 'gragas', 'ball', 'kaisa', 'sivir', 'kaisax', 'garen']

// When each reel lands, from the pull (ms); a near miss holds the last one.
const STOPS = [900, 1500, 2100]
const TEASE = 700

type Phase = 'idle' | 'rolling' | 'settled'

interface Props {
  table: Table
  onTable: (table: Table) => void
}

export function SlotMachine({ table, onTable }: Props) {
  const { t, i18n } = useTranslation('tavern')
  const n = (value: number) => formatNumber(value, i18n.language)
  const { slot, rules, wallet } = table
  const [phase, setPhase] = useState<Phase>('idle')
  const [spin, setSpin] = useState<Spin | null>(null)
  const [stopped, setStopped] = useState(0) // reels landed so far
  const [error, setError] = useState<string | null>(null)
  const [sound, setSound] = useState(() => readFlag('sound'))
  const reduced = useRef(false)
  const timers = useRef<number[]>([])

  useEffect(() => {
    reduced.current = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false
    const pending = timers.current
    return () => pending.forEach(clearTimeout)
  }, [])

  const later = (ms: number, fn: () => void) => {
    timers.current.push(window.setTimeout(fn, ms))
  }
  const cue = useCallback(
    (name: Parameters<typeof play>[0]) => {
      if (sound) play(name)
    },
    [sound],
  )

  const canSpin = phase !== 'rolling' && (slot.freeSpinReady || wallet.balance >= rules.slot.spin)

  const pull = async () => {
    if (!canSpin) return
    setError(null)
    setPhase('rolling')
    setStopped(0)
    setSpin(null)
    cue('tick')
    let result: Spin
    try {
      result = await spinSlot()
    } catch (err) {
      const code = errorOf(err).code
      setError(t(code === 'broke' ? 'machine.broke' : `errors.${code}`))
      setPhase('idle')
      return
    }
    setSpin(result)
    const stops = reduced.current ? [0, 0, 0] : STOPS.map((ms, i) => ms + (result.nearMiss && i === 2 ? TEASE : 0))
    stops.forEach((ms, i) =>
      later(ms, () => {
        setStopped(i + 1)
        cue('stop')
      }),
    )
    later(stops[2] + 150, () => {
      setPhase('settled')
      onTable(afterSpin(table, result))
      switch (result.prize) {
        case 'jackpot':
          cue('jackpot')
          break
        case 'big':
        case 'mid':
          cue('bell')
          break
        case 'refund':
          cue('coin')
          break
        case 'lose':
        case 'sivir':
          cue('sad')
          break
        case 'tax':
          cue('tax')
          break
        default:
          if (result.nearMiss) cue('sad')
      }
    })
  }

  const toggleSound = () => {
    const on = !sound
    setSound(on)
    writeFlag('sound', on)
    if (on) play('coin')
  }

  const shown = spin ?? slot.last[0] ?? null
  const mood = phase === 'settled' && spin ? moodOf(spin.prize) : phase === 'rolling' ? 'rolling' : 'idle'
  const faces = phase === 'rolling' ? spin?.reels : shown?.reels

  return (
    <section className="slot" aria-labelledby="slot-title" data-mood={mood}>
      <div className="slot__head">
        <h3 id="slot-title" className="bet-screen__title">
          {t('machine.title')}
        </h3>
        <button
          className="btn btn--ghost btn--sm slot__sound"
          type="button"
          aria-pressed={sound}
          onClick={toggleSound}
          aria-label={t(sound ? 'machine.soundOff' : 'machine.soundOn')}
        >
          <Icon name={sound ? 'check' : 'cross'} />
          {t('machine.sound')}
        </button>
      </div>
      <p className="bet-screen__aside">{t('machine.lead', { cost: n(rules.slot.spin) })}</p>

      <div className="slot__cabinet">
        <div className="slot__bulbs" aria-hidden="true">
          {Array.from({ length: 24 }, (_, i) => (
            <i key={i} style={{ '--i': i } as React.CSSProperties} />
          ))}
        </div>
        <p className="slot__jackpot">
          <span className="slot__jackpot-label">{t('machine.jackpot')}</span>
          <span className="slot__jackpot-value">{n(slot.jackpot)}</span>
        </p>
        <div className="slot__reels" role="img" aria-label={faces ? faces.map((f) => t(`machine.symbols.${f}`)).join(', ') : t('machine.reelsIdle')}>
          {[0, 1, 2].map((i) => {
            const face = faces?.[i]
            const landed = phase !== 'rolling' || stopped > i
            const index = face ? ORDER.indexOf(face) : 0
            return (
              <div key={i} className="slot__reel" data-rolling={!landed || undefined}>
                <div className="slot__strip" style={{ '--i': index } as React.CSSProperties}>
                  {[...ORDER, ...ORDER.slice(0, 2)].map((s, k) => (
                    <Face key={k} symbol={s} />
                  ))}
                </div>
              </div>
            )
          })}
        </div>
        <div className="slot__result" role="status" aria-live="polite">
          {phase === 'settled' && spin ? (
            <Result spin={spin} n={n} />
          ) : phase === 'rolling' ? (
            <span className="slot__result-text">{t('machine.rolling')}</span>
          ) : (
            <span className="slot__result-text slot__result-text--muted">
              {slot.freeSpinReady ? t('machine.freeToday') : t('machine.idle')}
            </span>
          )}
        </div>
        <button className="btn btn--primary slot__lever" type="button" disabled={!canSpin} aria-busy={phase === 'rolling' || undefined} onClick={pull}>
          {slot.freeSpinReady && phase !== 'rolling' ? t('machine.pullFree') : t('machine.pull', { cost: n(rules.slot.spin) })}
        </button>
        {error && (
          <p className="panel-status panel-status--error slot__error" role="alert">
            <Icon name="alert" />
            {error}
          </p>
        )}
      </div>

      <Paytable table={table} n={n} />

      <p className="bet-screen__aside">
        {t('machine.season', { count: slot.spins, spins: n(slot.spins), net: (slot.net >= 0 ? '+' : '−') + n(Math.abs(slot.net)) })}
      </p>
    </section>
  )
}

function moodOf(prize: Prize) {
  switch (prize) {
    case 'jackpot':
      return 'jackpot'
    case 'big':
    case 'mid':
    case 'refund':
      return 'win'
    case 'none':
      return 'none'
    default:
      return 'loss'
  }
}

// A face: champion squares from Data Dragon (Riot's game art, allowed; its
// logos are not), the basketball drawn here.
function Face({ symbol }: { symbol: Symbol }) {
  if (symbol === 'ball')
    return (
      <span className="slot__face slot__face--ball" data-symbol={symbol}>
        <svg viewBox="0 0 32 32" aria-hidden="true">
          <circle cx="16" cy="16" r="14" />
          <path d="M16 2v28M2 16h28M6 6c6 5 6 15 0 20M26 6c-6 5-6 15 0 20" fill="none" />
        </svg>
      </span>
    )
  return (
    <span className="slot__face" data-symbol={symbol}>
      <img src={championIcon(CHAMPION[symbol])} alt="" loading="lazy" draggable={false} />
    </span>
  )
}

const CHAMPION: Record<Exclude<Symbol, 'ball'>, string> = {
  velkoz: 'Velkoz',
  gragas: 'Gragas',
  kaisa: 'Kaisa',
  kaisax: 'Kaisa',
  teemo: 'Teemo',
  garen: 'Garen',
  sivir: 'Sivir',
}

function Result({ spin, n }: { spin: Spin; n: (v: number) => string }) {
  const { t } = useTranslation('tavern')
  const amount = n(Math.abs(spin.credit))
  return (
    <span className="slot__result-text" data-prize={spin.prize}>
      {spin.prize === 'jackpot' && <span className="slot__banner">{t('machine.jackpotBanner')}</span>}
      {spin.prize === 'none' ? t(spin.nearMiss ? 'machine.prizes.noneNear' : 'machine.prizes.none') : t(`machine.prizes.${spin.prize}`, { n: amount })}
      {spin.free && <span className="chip chip--accent">{t('machine.free')}</span>}
    </span>
  )
}

// What three of a kind pays, with the chance of each.
function Paytable({ table, n }: { table: Table; n: (v: number) => string }) {
  const { t } = useTranslation('tavern')
  const r = table.rules.slot
  const pct = (tenths: number) => n(tenths / 10) + '%'
  const rows: { symbol: Symbol; pays: string; chance: string }[] = [
    { symbol: 'velkoz', pays: t('machine.pays.jackpot'), chance: pct(r.chances[0]) },
    { symbol: 'gragas', pays: t('machine.pays.plus', { n: n(r.big) }), chance: pct(r.chances[1]) },
    { symbol: 'kaisa', pays: t('machine.pays.plus', { n: n(r.mid) }), chance: pct(r.chances[2]) },
    { symbol: 'ball', pays: t('machine.pays.refund'), chance: pct(r.chances[3]) },
    { symbol: 'teemo', pays: t('machine.pays.minus', { n: n(r.lose) }), chance: pct(r.chances[4]) },
    { symbol: 'garen', pays: t('machine.pays.tax', { n: n(r.taxPercent) }), chance: pct(r.chances[5]) },
    { symbol: 'sivir', pays: t('machine.pays.minus', { n: n(r.sivir) }), chance: pct(r.chances[6]) },
  ]
  return (
    <details className="slot__paytable">
      <summary>{t('machine.paytable')}</summary>
      <ul>
        {rows.map((row) => (
          <li key={row.symbol}>
            <span className="slot__paytable-faces" aria-hidden="true">
              <Face symbol={row.symbol} />
              <Face symbol={row.symbol} />
              <Face symbol={row.symbol} />
            </span>
            <span className="slot__paytable-name">
              {t(`machine.symbols.${row.symbol}`)}
              {row.symbol === 'teemo' && ` / ${t('machine.symbols.kaisax')}`}
            </span>
            <span className="slot__paytable-pays">{row.pays}</span>
            <span className="slot__paytable-chance">{row.chance}</span>
          </li>
        ))}
      </ul>
      <p className="bet-screen__aside">
        {t('machine.paytableNote', { n: n(r.jackpotSeed), share: n(r.jackpotLossShare), daily: n(r.jackpotDaily) })}
      </p>
    </details>
  )
}
