// Gnar Fu's patch notes (docs/arena.md, Patch notes; the user, 2026-12-07:
// "a partir de agora ajustes nos champs entram como patch notes, com nerf
// ou buff ou lançamento de herói do beco"). The facts live here — the
// version, the day, which hero, which kind — and each note's words in the
// arena locales under `patches.<version>.notes.<index>`, pt-BR and en. A
// new patch goes on top.

export type PatchKind = 'buff' | 'nerf' | 'new' | 'change'
// A hero by champion id (CHAMPIONS), or 'all' for a change to everyone.
export type PatchHero = 'Garen' | 'Velkoz' | 'Sivir' | 'Teemo' | 'Jinx' | 'Kaisa' | 'all'

export interface Patch {
  version: string
  date: string // YYYY-MM-DD, the day it went live
  notes: { hero: PatchHero; kind: PatchKind }[]
}

export const PATCHES: Patch[] = [
  {
    version: '1.2',
    date: '2026-12-08',
    notes: [
      { hero: 'all', kind: 'change' },
      { hero: 'Sivir', kind: 'nerf' },
      { hero: 'Velkoz', kind: 'change' },
      { hero: 'Teemo', kind: 'buff' },
      { hero: 'Kaisa', kind: 'change' },
      { hero: 'Jinx', kind: 'buff' },
      { hero: 'all', kind: 'change' },
    ],
  },
  {
    version: '1.1',
    date: '2026-12-07',
    notes: [
      { hero: 'Garen', kind: 'change' },
      { hero: 'Sivir', kind: 'nerf' },
      { hero: 'Kaisa', kind: 'nerf' },
      { hero: 'Velkoz', kind: 'buff' },
      { hero: 'Teemo', kind: 'change' },
      { hero: 'Jinx', kind: 'change' },
      { hero: 'all', kind: 'change' },
    ],
  },
  {
    version: '1.0',
    date: '2026-12-07',
    notes: [
      { hero: 'Garen', kind: 'new' },
      { hero: 'Velkoz', kind: 'new' },
      { hero: 'Sivir', kind: 'new' },
      { hero: 'Teemo', kind: 'new' },
      { hero: 'Jinx', kind: 'new' },
      { hero: 'Kaisa', kind: 'new' },
    ],
  },
]
