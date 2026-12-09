import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Icon } from '../../components/Icon'
import { formatDay, formatNumber } from '../../format'
import { championIcon } from '../../players/card'
import { readFlag, writeFlag } from '../progress'
import { afterSpin, errorOf, pairOf, type Spin, spinSlot, type Symbol, type Table } from './api'
import { play } from './sounds'

// The slot machine — "o jogo do Rengarzinho" (docs/tavern.md, Slot
// machine; design-manual → System window, Slot machine). The server draws
// the spin; the screen only shows it: three reels roll and stop one by
// one on the faces the server sent, a pair holds the last reel a beat
// longer, then the lights say what it paid. Coins (one to three) scale
// the wins; Rengar's free spins play in green; the week's jackpot and the
// queue of closed weeks show on top. Sounds are synthesized and off until
// turned on; under reduced motion the reels just show the result.

// The faces around a reel, in the order they roll past (bets.reelOrder).
const ORDER: Symbol[] = ['velkoz', 'teemo', 'gragas', 'rengar', 'ball', 'kaisa', 'sivir', 'kaisax', 'garen', 'gareng']

// When each reel lands, from the pull (ms); a pair holds the last one.
const STOPS = [900, 1500, 2100]
const TEASE = 700

type Phase = 'idle' | 'rolling' | 'settled'
type Mood = 'idle' | 'rolling' | 'win' | 'jackpot' | 'loss' | 'none' | 'bonus'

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
  const [coins, setCoins] = useState(1)
  const [sound, setSound] = useState(() => readFlag('sound'))
  const [shower, setShower] = useState(0) // a key: each win rains anew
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

  const inBonus = slot.bonusLeft > 0
  const cost = inBonus || slot.freeSpinReady ? 0 : rules.slot.spin * coins
  const canSpin = phase !== 'rolling' && wallet.balance >= cost

  const pull = async () => {
    if (!canSpin) return
    setError(null)
    setPhase('rolling')
    setStopped(0)
    setSpin(null)
    cue('tick')
    let result: Spin
    try {
      result = await spinSlot(coins)
    } catch (err) {
      const code = errorOf(err).code
      setError(t(code === 'broke' ? 'machine.broke' : `errors.${code}`))
      setPhase('idle')
      return
    }
    setSpin(result)
    const pair = pairOf(result.prize) !== null
    const stops = reduced.current ? [0, 0, 0] : STOPS.map((ms, i) => ms + (pair && i === 2 ? TEASE : 0))
    stops.forEach((ms, i) =>
      later(ms, () => {
        setStopped(i + 1)
        cue('stop')
      }),
    )
    later(stops[2] + 150, () => {
      setPhase('settled')
      onTable(afterSpin(table, result))
      const mood = moodOf(result)
      if (mood === 'win' || mood === 'jackpot' || mood === 'bonus') setShower((k) => k + 1)
      switch (result.prize) {
        case 'jackpot':
          cue('jackpot')
          break
        case 'big':
        case 'rengar':
          cue('bell')
          break
        case 'mid':
        case 'small':
        case 'refund':
          cue('coin')
          break
        case 'tax':
        case 'taxgold':
          cue('tax')
          break
        case 'sivir':
          cue('sad')
          break
        case 'none':
          break
        default:
          // A pair: what it paid says it (nothing below MAX).
          if (result.credit > 0) cue('coin')
          else if (result.credit < 0) cue('sad')
          else if (mood === 'bonus') cue('bell')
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
  const mood: Mood = phase === 'settled' && spin ? moodOf(spin) : phase === 'rolling' ? 'rolling' : inBonus ? 'bonus' : 'idle'
  const faces = phase === 'rolling' ? spin?.reels : shown?.reels
  const coinsShown = inBonus ? slot.bonusCoins : coins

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
        {shower > 0 && (
          <div key={shower} className="slot__shower" aria-hidden="true">
            {Array.from({ length: 20 }, (_, i) => (
              <i key={i} style={{ '--x': (i * 37) % 100, '--d': (i * 53) % 700 } as React.CSSProperties} />
            ))}
          </div>
        )}
        <p className="slot__jackpot">
          <span className="slot__jackpot-label">{t('machine.jackpot')}</span>
          <span className="slot__jackpot-value">{n(slot.jackpot)}</span>
        </p>
        {slot.queue.length > 0 && (
          <p className="slot__queue">
            {t('machine.queue', {
              count: slot.queue.length,
              list: slot.queue.map((j) => `${formatDay(j.week.slice(0, 10), i18n.language)}: ${n(j.amount)}`).join(' · '),
            })}
          </p>
        )}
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
            <Result spin={spin} n={n} rules={rules.slot} />
          ) : phase === 'rolling' ? (
            <span className="slot__result-text">{t('machine.rolling')}</span>
          ) : (
            <span className="slot__result-text slot__result-text--muted">
              {inBonus
                ? t('machine.bonusLeft', { count: slot.bonusLeft, coins: n(slot.bonusCoins) })
                : slot.freeSpinReady
                  ? t('machine.freeToday')
                  : t('machine.idle')}
            </span>
          )}
        </div>
        <p className="slot__balance">
          <span>{t('wallet.balance')}</span>
          <span className="slot__balance-value">{n(wallet.balance)}</span>
        </p>
        <div className="slot__coins">
          <span className="slot__coins-label" id="slot-coins-label">
            {t('machine.coins')}
          </span>
          <div className="segmented" role="group" aria-labelledby="slot-coins-label">
            {[1, rules.slot.maxCoins].map((c) => (
              <button
                key={c}
                className="segmented__option"
                type="button"
                aria-pressed={coinsShown === c}
                disabled={inBonus || phase === 'rolling'}
                onClick={() => setCoins(c)}
                aria-label={t('machine.coin', { count: c })}
              >
                <span className="slot__coin-icons" aria-hidden="true">
                  {Array.from({ length: c }, (_, k) => (
                    <i key={k} />
                  ))}
                </span>
                {c === rules.slot.maxCoins ? t('machine.max') : n(c)}
              </button>
            ))}
          </div>
          <ul className="slot__tiers">
            {[1, rules.slot.maxCoins].map((c) => (
              <li key={c} className="slot__tier" aria-current={coinsShown === c ? 'true' : undefined}>
                <span className="slot__tier-cost">{n(rules.slot.spin * c)}</span>
                <span>
                  {t(`machine.tiers.${c === 1 ? 'one' : 'max'}`, {
                    times: n(rules.slot.maxTimes),
                    third: n(Math.floor((rules.slot.mid * rules.slot.pairThirdPercent) / 100)),
                    pairPenalty: n(rules.slot.pairPenaltyTimes),
                    cap: n(rules.slot.jackpotCap),
                    velkoz: n(rules.slot.maxVelkoz),
                    pair: n(rules.slot.pairVelkoz),
                  })}
                </span>
              </li>
            ))}
          </ul>
        </div>
        <button className="btn btn--primary slot__lever" type="button" disabled={!canSpin} aria-busy={phase === 'rolling' || undefined} onClick={pull}>
          {phase !== 'rolling' && inBonus
            ? t('machine.pullBonus')
            : phase !== 'rolling' && slot.freeSpinReady
              ? t('machine.pullFree')
              : t('machine.pull', { cost: n(rules.slot.spin * coins) })}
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

function moodOf(spin: Spin): Mood {
  switch (spin.prize) {
    case 'jackpot':
      return 'jackpot'
    case 'rengar':
      return 'bonus'
    case 'pair-rengar':
      return 'bonus' // two Rengar give a spin at any coins
    case 'none':
      return 'none'
    default:
      return spin.credit > 0 ? 'win' : spin.credit < 0 ? 'loss' : 'none'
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
  rengar: 'Rengar',
  teemo: 'Teemo',
  garen: 'Garen',
  gareng: 'Garen',
  sivir: 'Sivir',
}

function Result({ spin, n, rules }: { spin: Spin; n: (v: number) => string; rules: Table['rules']['slot'] }) {
  const { t } = useTranslation('tavern')
  const amount = n(Math.abs(spin.credit))
  const big = spin.prize === 'big' || (spin.credit > 0 && spin.cost > 0 && spin.credit >= spin.cost * 10)
  return (
    <span className="slot__result-text" data-prize={spin.prize}>
      {spin.prize === 'jackpot' && <span className="slot__banner">{t('machine.jackpotBanner')}</span>}
      {spin.prize !== 'jackpot' && big && <span className="slot__banner slot__banner--big">{t('machine.bigWin')}</span>}
      {(spin.prize === 'rengar' || spin.prize === 'pair-rengar') && (
        <span className="slot__banner slot__banner--bonus">{t('machine.bonusBanner')}</span>
      )}
      {pairOf(spin.prize) !== null && spin.coins < rules.maxCoins && spin.credit === 0 && spin.prize !== 'pair-rengar'
        ? t('machine.prizes.pairClose') // at one coin only Kai'Sa and Rengar pairs pay; the rest is just close
        : t(`machine.prizes.${spin.prize}`, { n: amount, spins: n(rules.bonusSpins) })}
      {spin.free && <span className="chip chip--accent">{t('machine.free')}</span>}
      {spin.bonus && <span className="chip chip--success">{t('machine.bonus')}</span>}
    </span>
  )
}



// What three of a kind and a pair pay, with the chance of three.
function Paytable({ table, n }: { table: Table; n: (v: number) => string }) {
  const { t } = useTranslation('tavern')
  const r = table.rules.slot
  const pct = (hundredths: number) => n(hundredths / 100) + '%'
  // A chance that differs by tier says both (2026-12-09: Vel'Koz and Sivir).
  const chance = (i: number) => (r.chances[i] === r.maxChances[i] ? pct(r.chances[i]) : t('machine.pays.chanceTiers', { one: pct(r.chances[i]), max: pct(r.maxChances[i]) }))
  // Three at any coins; a pair at MAX: a good one its share of three, a
  // bad one ×pairPenaltyTimes (one coin: only golden Kai'Sa's third and
  // Rengar's spin, said in the tier lines).
  const rows: { symbol: Symbol; three: string; two: string; chance: string }[] = [
    { symbol: 'velkoz', three: t('machine.pays.jackpot', { cap: n(r.jackpotCap), max: n(r.maxVelkoz) }), two: t('machine.pays.plus', { n: n(r.pairVelkoz) }), chance: chance(0) },
    { symbol: 'gragas', three: t('machine.pays.plus', { n: n(r.big) }), two: t('machine.pays.plus', { n: n(Math.floor((r.big * r.maxTimes * r.pairShare) / 100)) }), chance: chance(1) },
    { symbol: 'kaisa', three: t('machine.pays.plus', { n: n(r.mid) }), two: t('machine.pays.plus', { n: n(Math.floor((r.mid * r.maxTimes * r.pairShare) / 100)) }), chance: chance(2) },
    { symbol: 'ball', three: t('machine.pays.refund'), two: t('machine.pays.nothing'), chance: chance(3) },
    { symbol: 'rengar', three: t('machine.pays.spins', { count: r.bonusSpins }), two: t('machine.pays.spins', { count: 1 }), chance: chance(4) },
    { symbol: 'teemo', three: t('machine.pays.plus', { n: n(r.small) }), two: t('machine.pays.plus', { n: n(Math.floor((r.small * r.maxTimes * r.pairShare) / 100)) }), chance: chance(5) },
    { symbol: 'garen', three: t('machine.pays.tax', { n: n(r.taxPercent) }), two: t('machine.pays.tax', { n: n(r.taxPercent * r.pairPenaltyTimes) }), chance: chance(6) },
    { symbol: 'sivir', three: t('machine.pays.minus', { n: n(r.sivir) }), two: t('machine.pays.minus', { n: n(r.sivir * r.pairPenaltyTimes) }), chance: chance(7) },
    { symbol: 'gareng', three: t('machine.pays.tax', { n: n(r.taxGold) }), two: t('machine.pays.tax', { n: n(r.taxGold * r.pairPenaltyTimes) }), chance: chance(8) },
  ]
  return (
    <details className="slot__paytable">
      <summary>{t('machine.paytable')}</summary>
      <div className="slot__paytable-head" aria-hidden="true">
        <span />
        <span />
        <span>{t('machine.paytableHead.three')}</span>
        <span>{t('machine.paytableHead.two')}</span>
        <span className="slot__paytable-chance">{t('machine.paytableHead.chance')}</span>
      </div>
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
            <span className="slot__paytable-pays">{row.three}</span>
            <span className="slot__paytable-two">{row.two}</span>
            <span className="slot__paytable-chance">{row.chance}</span>
          </li>
        ))}
      </ul>
      <p className="bet-screen__aside">{t('machine.paytableNote', { n: n(r.jackpotSeed), daily: n(r.jackpotDaily) })}</p>
    </details>
  )
}
