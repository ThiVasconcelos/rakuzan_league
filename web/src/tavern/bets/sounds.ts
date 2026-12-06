// The slot machine's sounds (docs/tavern.md, Slot machine): synthesized
// in the browser with the Web Audio API, no recordings and nothing of
// Riot's. Off until the player turns them on (progress.ts, `sound`); a
// browser without AudioContext simply stays silent.

type Cue = 'tick' | 'stop' | 'coin' | 'bell' | 'sad' | 'tax' | 'jackpot'

let context: AudioContext | null = null

function ctx(): AudioContext | null {
  if (context) return context
  if (typeof window === 'undefined' || typeof window.AudioContext !== 'function') return null
  context = new window.AudioContext()
  return context
}

// One note: an oscillator through a quick envelope.
function note(
  ac: AudioContext,
  { type, from, to, start, length, gain }: { type: OscillatorType; from: number; to?: number; start: number; length: number; gain: number },
) {
  const osc = ac.createOscillator()
  const env = ac.createGain()
  osc.type = type
  const t0 = ac.currentTime + start
  osc.frequency.setValueAtTime(from, t0)
  if (to !== undefined) osc.frequency.exponentialRampToValueAtTime(to, t0 + length)
  env.gain.setValueAtTime(0.0001, t0)
  env.gain.exponentialRampToValueAtTime(gain, t0 + 0.01)
  env.gain.exponentialRampToValueAtTime(0.0001, t0 + length)
  osc.connect(env).connect(ac.destination)
  osc.start(t0)
  osc.stop(t0 + length + 0.02)
}

export function play(cue: Cue) {
  const ac = ctx()
  if (!ac) return
  if (ac.state === 'suspended') void ac.resume()
  switch (cue) {
    case 'tick': // a reel passing a notch
      note(ac, { type: 'square', from: 900, to: 600, start: 0, length: 0.03, gain: 0.03 })
      return
    case 'stop': // a reel landing
      note(ac, { type: 'triangle', from: 300, to: 180, start: 0, length: 0.09, gain: 0.08 })
      return
    case 'coin': // a Kraken clinking
      note(ac, { type: 'sine', from: 1800, start: 0, length: 0.12, gain: 0.07 })
      note(ac, { type: 'sine', from: 2400, start: 0.03, length: 0.1, gain: 0.05 })
      return
    case 'bell': // a win
      ;[523, 659, 784].forEach((f, i) => note(ac, { type: 'triangle', from: f, start: i * 0.09, length: 0.35, gain: 0.08 }))
      return
    case 'jackpot': // the bell, then the fanfare
      ;[523, 659, 784, 1046, 784, 1046, 1318].forEach((f, i) =>
        note(ac, { type: 'triangle', from: f, start: i * 0.12, length: 0.4, gain: 0.09 }),
      )
      for (let i = 0; i < 12; i++) note(ac, { type: 'sine', from: 1800 + (i % 3) * 300, start: 0.9 + i * 0.07, length: 0.1, gain: 0.05 })
      return
    case 'sad': // Sivir, Teemo, the plain Kai'Sa
      note(ac, { type: 'sawtooth', from: 220, to: 110, start: 0, length: 0.5, gain: 0.05 })
      return
    case 'tax': // Demacia's tax: a low horn
      note(ac, { type: 'sawtooth', from: 147, start: 0, length: 0.5, gain: 0.05 })
      note(ac, { type: 'sawtooth', from: 110, start: 0.25, length: 0.6, gain: 0.05 })
      return
  }
}
