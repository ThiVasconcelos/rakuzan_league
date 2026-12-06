// Walk progress on this device (docs/tavern.md). Moves server-side with
// sign-in; until then storage may be blocked, and the walk still works.

const KEYS = {
  // The doorman knows you: the password was given once.
  known: 'tavern.known',
  // Reached Garen's table at least once: unlocks the skip toggle.
  walked: 'tavern.walked',
  // Open the system window straight away next time.
  skip: 'tavern.skip',
  // The slot machine's sounds, turned on by the player (off by default).
  sound: 'tavern.sound',
} as const

export type Flag = keyof typeof KEYS

export function readFlag(flag: Flag): boolean {
  try {
    return localStorage.getItem(KEYS[flag]) === '1'
  } catch {
    return false
  }
}

export function writeFlag(flag: Flag, on: boolean) {
  try {
    if (on) localStorage.setItem(KEYS[flag], '1')
    else localStorage.removeItem(KEYS[flag])
  } catch {
    // Not saved; it only lasts this visit.
  }
}

// A league joke, not a secret: case and extra spaces do not matter.
const PASSWORD = 'KOBA DE CALCINHA'

export function isPassword(input: string): boolean {
  return input.trim().split(/\s+/).join(' ').toUpperCase() === PASSWORD
}
