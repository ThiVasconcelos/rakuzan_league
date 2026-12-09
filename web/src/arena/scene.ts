import * as THREE from 'three'
import { championIcon } from '../players/card'
import { box, canvasTexture, disposeTree, glow, place } from '../tavern/kit'
import { type Look, PixelRenderer } from '../tavern/pixel'
import type { BoomState, PlayerState, Seat, StartMsg, StateMsg } from './socket'

// The arena (docs/arena.md, The game): a fixed isometric camera over one
// map — a floor in the Rift's palette, four pillars, walls — rendered
// through the tavern's pixel shader. Players are circular champion icons
// on billboards, boomerangs spinning slabs in the player's colour. The
// scene draws between the last two server states (one tick behind).

const LOOK: Look = {
  palette: [
    '#0b0e0a', '#141a12', '#1d2619', '#273321', '#33432a', '#43583a', '#577047', '#6e8a58', '#8aa86e', '#a9c48a',
    '#2a2318', '#3f3522', '#5b4c30', '#7a6742', '#9c8a5c',
    '#1a2238', '#2c3a62', '#3f5a9c', '#5b7fd1', '#8fb2ef',
    '#4a1216', '#8a2628', '#d2443a', '#f07878',
    '#b5793a', '#d99a48', '#f0be5e', '#ffdc8a',
    '#2f1a3f', '#55307a', '#8752b5', '#c08ae8', '#e05aa6',
    '#0f3a3a', '#1f6e66', '#3cc2ae', '#9af2e2',
    '#4a4246', '#7a7074', '#b4aaa8', '#e8e2dc', '#ffffff',
  ],
  ink: '#0b0e0a',
  exposure: 1.1,
  vignette: 0.35,
}

// Champion colours for the boomerangs and the rings.
const COLORS: Record<string, string> = {
  Garen: '#5b7fd1',
  Velkoz: '#c08ae8',
  Sivir: '#f0be5e',
  Teemo: '#8aa86e',
  Jinx: '#e05aa6',
  Kaisa: '#8752b5',
}
export const champColor = (champion: string) => COLORS[champion] ?? '#e8e2dc'

// Player colours (the user, 2026-12-09: "deixa a cor do boneco
// irrelevante ao herói, aí cada um sabe qual a sua cor no game"): a
// puppet, its ring and its boomerang wear their seat's colour, the first
// seat the first colour and so on — ten, for the temple's ten. Two who
// pick the same hero never look alike. The lobby's hero picker keeps the
// heroes' own colours (champColor).
const PLAYER_COLORS = ['#4f8ff0', '#e8524f', '#5ec46a', '#f2c14e', '#c07ae8', '#f08a3c', '#4fc3c8', '#f06fb0', '#e8e2dc', '#a0d65a']

// seatColors: each player's colour in a match, by seat order — the same
// for every client.
export function seatColors(players: { id: number }[]): Map<number, string> {
  return new Map(players.map((p, i) => [p.id, PLAYER_COLORS[i % PLAYER_COLORS.length]]))
}
const FALLEN = new THREE.Color('#6b6b6b')

const TICK = 1 / 30

interface Puppet {
  group: THREE.Group
  icon: THREE.Sprite
  ring: THREE.Mesh
  shadow: THREE.Mesh
  slash: THREE.Mesh
  held: THREE.Mesh // the boomerang in hand, shown only while holding
  blades: THREE.Group // Garen's spin
  shield: THREE.Mesh // the bubble of a shield
  fading: THREE.Material[] // what dims for stealth
  color: THREE.Color
  // The walk (the user, 2026-12-08: "animação da caminhada"): the body
  // bobs and the feet step with the ground covered.
  body: THREE.Mesh
  feet: [THREE.Mesh, THREE.Mesh]
  wind: THREE.Group // streaks at the feet while running faster (rush)
  stride: number // radians of the step cycle
  swing: number // 0 standing, 1 walking: eases between
  heading: [number, number] // the way it last moved (unit, arena space)
  last: [number, number] // where it was last frame
}

interface Boom {
  mesh: THREE.Mesh
  color: THREE.Color
}

// How high the tide cave's boat deck sits: above the water's top (0.1).
const BOAT_DECK = 0.14
// And a bridge's planks (a 0.14 deck on the floor): the puppets stand on them.
const BRIDGE_DECK = 0.14

export class ArenaScene {
  private readonly canvas = document.createElement('canvas')
  private readonly pixel: PixelRenderer
  private readonly scene = new THREE.Scene()
  private readonly camera = new THREE.PerspectiveCamera(22, 1, 0.1, 90)
  private readonly puppets = new Map<number, Puppet>()
  private readonly booms = new Map<number, Boom>()
  private readonly props = new Map<string, THREE.Object3D>() // shrooms, rockets, bolts by key
  // The blocks that can hide a puppet behind them (crates, columns): each
  // fades while a player stands in its shadow (the user, 2026-12-07: "a
  // parte do mapa fica meio que sobre o personagem").
  private decks: { X: number; Y: number; W: number; H: number }[] = [] // the bridges' planks, to stand on
  private dustAt = 0 // when the spiked ball last kicked up sand
  private readonly blocks: { mesh: THREE.Mesh; material: THREE.MeshLambertMaterial | THREE.MeshBasicMaterial; X: number; Y: number; W: number; H: number; h: number }[] = []
  // Death effects (the user, 2026-12-07: "quando cai ou bate em algo que
  // mata, deixa mais vivo"): chips flung from where someone died, settling
  // on the floor, a stain that fades, a ripple on water; and the maps'
  // own life — lava that breathes, water that sparkles.
  private readonly fx: { mesh: THREE.Mesh; v: THREE.Vector3; life: number; max: number; rise: boolean }[] = []
  private readonly fades: { mesh: THREE.Mesh; life: number; max: number; grow: number }[] = []
  private lastEvents: StateMsg | null = null
  private lava: THREE.MeshBasicMaterial | null = null
  private readonly waters: THREE.Texture[] = [] // the water's waves, drifting (tickFx)
  private readonly sparkles: THREE.Mesh[] = []
  private ground: 'water' | 'lava' | 'spikes' | 'void' | 'floor' = 'floor'
  // viewer: the playing viewer's id (their shrooms alone are drawn); undefined for a watcher.
  viewer: number | undefined
  private readonly zone: THREE.LineSegments
  private prev: StateMsg | null = null
  private next: StateMsg | null = null
  private nextAt = 0
  private frame = 0
  private last = performance.now()
  private readonly observer: ResizeObserver
  private readonly motion: boolean

  constructor(host: HTMLElement, start: StartMsg, motion: boolean) {
    this.motion = motion
    this.canvas.setAttribute('aria-hidden', 'true')
    this.pixel = new PixelRenderer(this.canvas)
    host.append(this.canvas)
    this.observer = new ResizeObserver(() => this.pixel.resize())
    this.observer.observe(host)
    this.pixel.observeSize((width, height) => {
      this.camera.aspect = width / height
      this.fit(start.width, start.height)
    })
    this.pixel.setLook(LOOK)
    this.pixel.resize()
    this.build(start)
    this.zone = this.buildZone()
    this.scene.add(this.zone)
    this.fit(start.width, start.height)
    this.pixel.compile(this.scene, this.camera)
    this.frame = requestAnimationFrame(this.tick)
  }

  // The maps (docs/arena.md, The maps), each its own look: the alley is
  // cobbles and crates; Vel'Koz's pit is void-purple stone with chasms.
  // shade registers a prop's mesh to fade while a puppet stands behind it
  // (the taller props of the newer maps skipped this: the user, 2026-12-07,
  // "alguns mapas estavam com aquele bug de sobrepor os personagens").
  private shade<T extends THREE.Mesh>(mesh: T, p: { X: number; Y: number; W: number; H: number }, h: number): T {
    const material = (mesh.material as THREE.MeshLambertMaterial | THREE.MeshBasicMaterial).clone()
    material.transparent = true
    mesh.material = material
    this.blocks.push({ mesh, material, X: p.X, Y: p.Y, W: p.W, H: p.H, h })
    return mesh
  }

  private build(start: StartMsg) {
    const { width, height, pillars, holes } = start
    const pit = start.map.startsWith('Po')
    const docks = start.map.startsWith('Cais')
    const temple = start.map.startsWith('Templo') // the Wuju Temple: warm stone, gold light
    const colosseum = start.map.startsWith('Coliseu') // Noxus: sand, bronze, spike pits
    const forge = start.map.startsWith('Forja') // Ornn: basalt islands on lava
    const bilge = start.map.startsWith('Águas') // Bilgewater: wet stone in a river, spectral lanterns
    const oasis = start.map.startsWith('Oásis') // Shurima: sand, a moat, pools, obelisks
    const cave = start.map.startsWith('Gruta') // the tide cave: grey rock, a turquoise pool
    // The light per map: sky colour, ground colour, sun.
    const light = pit
      ? ['#0a0612', '#b58cff', '#1a0f2a', '#d9b8ff']
      : docks
        ? ['#06090f', '#8fb8d8', '#14202c', '#ffd9a0']
        : temple
          ? ['#100b06', '#ffd27a', '#2c1d0e', '#ffe3a8']
          : colosseum
            ? ['#120c06', '#ffe6c0', '#8a6a44', '#fff0d0']
            : forge
              ? ['#0c0503', '#ffa070', '#3a1a10', '#ffc090']
              : bilge
                ? ['#06101a', '#9fd8ff', '#10202a', '#ffe0b0']
                : oasis
                  ? ['#140c04', '#ffe0a0', '#3a2a10', '#fff0c0']
                  : cave
                    ? ['#05080a', '#c8d0d0', '#1a1c1e', '#e8f0f0']
                    : ['#0b0e0a', '#9fc2ff', '#2a3a1a', '#ffe6b0']
    this.scene.background = new THREE.Color(light[0])
    this.scene.add(new THREE.HemisphereLight(light[1], light[2], 0.9))
    const sun = new THREE.DirectionalLight(light[3], 1.6)
    sun.position.set(6, 14, 8)
    this.scene.add(sun)

    // The floor, pixel texels: cobbles in the alley, dark stone in the pit.
    const floor = new THREE.MeshLambertMaterial({
      map: canvasTexture(
        64,
        (ctx, rand) => {
          // The new maps' grounds: a base colour, two speckles and a rare
          // accent fleck (blood on the sand, embers in the basalt).
          const ground: Record<string, [string, string, string, string]> = {
            colosseum: ['#b08a5a', '#c49a68', '#8e6c44', '#a8341f'],
            forge: ['#4a3c36', '#5a4a42', '#33281f', '#ff7a2a'],
            bilge: ['#5a5f5c', '#6e7470', '#454a48', '#3f8a7a'],
            oasis: ['#c89a5a', '#d8aa6a', '#a07a44', '#e8c88a'],
            cave: ['#3e3a38', '#4c4744', '#302c2a', '#6a8a84'],
          }
          const which = colosseum ? 'colosseum' : forge ? 'forge' : bilge ? 'bilge' : oasis ? 'oasis' : cave ? 'cave' : null
          ctx.fillStyle = which ? ground[which][0] : pit ? '#2a1f3a' : docks ? '#5a4631' : temple ? '#5c4a30' : '#3b3431'
          ctx.fillRect(0, 0, 64, 64)
          if (which) {
            const [, a, b, fleck] = ground[which]
            for (let i = 0; i < 1100; i++) {
              ctx.fillStyle = rand() < 0.02 ? fleck : rand() < 0.5 ? a : b
              ctx.fillRect(Math.floor(rand() * 64), Math.floor(rand() * 64), 1, 1)
            }
            return
          }
          if (docks) {
            // Quay planks: long boards with dark seams.
            for (let y = 0; y < 64; y += 8) {
              ctx.fillStyle = '#3e3022'
              ctx.fillRect(0, y, 64, 1)
              ctx.fillStyle = rand() < 0.5 ? '#66503a' : '#4f3d2c'
              ctx.fillRect(Math.floor(rand() * 64), y + 1, 12, 7)
            }
          }
          for (let i = 0; i < 900; i++) {
            ctx.fillStyle = pit ? (rand() < 0.5 ? '#36284a' : '#1f1630') : docks ? (rand() < 0.5 ? '#6a5540' : '#473624') : rand() < 0.5 ? '#4a423e' : '#2b2624'
            ctx.fillRect(Math.floor(rand() * 64), Math.floor(rand() * 64), 1, 1)
          }
        },
        4,
      ),
    })
    this.scene.add(place(box(width, 0.2, height, floor), 0, -0.1, 0))
    if (!pit && !docks && !colosseum && !forge && !bilge && !oasis && !cave) {
      // The alley's worn path, a cross of planks.
      // Its top sits under the puppets' floor rings and shadows (0.015 and
      // 0.02), which it used to cover (the user, 2026-12-07).
      const lane = new THREE.MeshLambertMaterial({ color: '#5b4c30' })
      this.scene.add(place(box(width, 0.02, 1.2, lane), 0, -0.004, 0))
      this.scene.add(place(box(1.2, 0.02, height, lane), 0, -0.004, 0))
    }

    // Walls: low stone, so the camera sees over them.
    const stone = new THREE.MeshLambertMaterial({
      color: pit
        ? '#4a3a66'
        : docks
          ? '#4c3a2a'
          : temple
            ? '#a08a5a'
            : colosseum
              ? '#7a5a3a'
              : forge
                ? '#6a5248'
                : bilge
                  ? '#3e4a4a'
                  : oasis
                    ? '#8a6a40'
                    : cave
                      ? '#3a3e40'
                      : '#7a7074',
    })
    const wallH = 0.7
    this.scene.add(place(box(width + 0.6, wallH, 0.3, stone), 0, wallH / 2, -height / 2 - 0.15))
    this.scene.add(place(box(width + 0.6, wallH, 0.3, stone), 0, wallH / 2, height / 2 + 0.15))
    this.scene.add(place(box(0.3, wallH, height + 0.6, stone), -width / 2 - 0.15, wallH / 2, 0))
    this.scene.add(place(box(0.3, wallH, height + 0.6, stone), width / 2 + 0.15, wallH / 2, 0))

    // Pillars: crates and tables in the alley; void shards in the pit.
    const block = new THREE.MeshLambertMaterial({ color: pit ? '#5a3f8f' : docks ? '#7a5a36' : temple ? '#c9a45a' : '#6e4e2e' })
    for (const p of pillars) {
      // At the docks the big squares are barrels, the small ones lantern posts.
      const barrel = docks && p.W === p.H && p.W > 0.9
      const post = docks && p.W === p.H && p.W <= 0.9
      const h = pit ? 1.6 : post ? 2.2 : barrel ? 1.3 : p.H < 1 ? 0.8 : 1.2
      if (barrel) {
        // A barrel: a round cask with iron hoops.
        const r = p.W / 2
        this.scene.add(this.shade(place(new THREE.Mesh(new THREE.CylinderGeometry(r * 0.88, r, h, 10), block), p.X, h / 2, -p.Y), p, h))
        for (const y of [0.3, h - 0.3]) this.scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(r * 1.03, r * 1.03, 0.08, 10), new THREE.MeshLambertMaterial({ color: '#2b2622' })), p.X, y, -p.Y))
        continue
      }
      if (bilge && Math.abs(p.X) > 10) {
        // A palm on the bank: a bent trunk and a crown of fronds.
        this.scene.add(this.shade(place(new THREE.Mesh(new THREE.CylinderGeometry(0.1, 0.16, 1.8, 6), new THREE.MeshLambertMaterial({ color: '#6a4a2a' })), p.X, 0.9, -p.Y), p, 2.1))
        this.scene.add(this.shade(place(new THREE.Mesh(new THREE.ConeGeometry(0.75, 0.5, 6), new THREE.MeshLambertMaterial({ color: '#2e6a3a' })), p.X, 1.9, -p.Y), { ...p, W: 1.5, H: 1.5 }, 2.1))
        continue
      }
      if (bilge) {
        // A spectral lantern: a stone post with the Isles' green flame.
        this.scene.add(this.shade(place(box(0.5, 0.9, 0.5, new THREE.MeshLambertMaterial({ color: '#4a5250' })), p.X, 0.45, -p.Y), p, 1.3))
        this.scene.add(this.shade(place(box(0.34, 0.34, 0.34, glow('#5ff0c8', 1.4)), p.X, 1.1, -p.Y), p, 1.3))
        const ghost = new THREE.PointLight('#5ff0c8', 1.1, 6)
        ghost.position.set(p.X, 1.3, -p.Y)
        this.scene.add(ghost)
        continue
      }
      if (oasis && p.W === p.H) {
        // An obelisk: tall sandstone with a gold flame on top.
        this.scene.add(this.shade(place(box(0.7, 1.9, 0.7, new THREE.MeshLambertMaterial({ color: '#d8b878' })), p.X, 0.95, -p.Y), p, 2.2))
        this.scene.add(this.shade(place(box(0.36, 0.3, 0.36, glow('#ffc94a', 1.4)), p.X, 2.05, -p.Y), p, 2.2))
        continue
      }
      if (forge && p.W === p.H) {
        // A brazier: a dark basalt bowl with fire on top and its light, as
        // wide as its square.
        const k = p.W / 1.2
        this.scene.add(this.shade(place(new THREE.Mesh(new THREE.CylinderGeometry(0.5 * k, 0.65 * k, 0.9, 8), new THREE.MeshLambertMaterial({ color: '#4a3a34' })), p.X, 0.45, -p.Y), p, 1.6))
        this.scene.add(this.shade(place(new THREE.Mesh(new THREE.ConeGeometry(0.42 * k, 0.7, 6), glow('#ff8a2a', 1.6)), p.X, 1.25, -p.Y), p, 1.6))
        const fire = new THREE.PointLight('#ff7a2a', 1.4, 7)
        fire.position.set(p.X, 1.5, -p.Y)
        this.scene.add(fire)
        continue
      }
      if (post) {
        // A lantern post: a dark pole with a warm light on top.
        this.scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.12, 0.16, h, 6), new THREE.MeshLambertMaterial({ color: '#2b2622' })), p.X, h / 2, -p.Y))
        this.scene.add(place(box(0.5, 0.5, 0.5, glow('#ffb347', 1.1)), p.X, h + 0.2, -p.Y))
        const lamp = new THREE.PointLight('#ffb347', 1.2, 7)
        lamp.position.set(p.X, h + 0.2, -p.Y)
        this.scene.add(lamp)
        continue
      }
      if (forge && p.W !== p.H) {
        // Ornn's anvil: a dark iron foot, a narrow waist, a wide pale face
        // with a horn to one side, and an ember on it (a plain block with a
        // loose glow until the user, 2026-12-08: "o pilar bugado").
        const iron = new THREE.MeshLambertMaterial({ color: '#3c3c44' })
        const face = new THREE.MeshLambertMaterial({ color: '#76767f' })
        this.scene.add(this.shade(place(box(p.W * 0.8, 0.22, p.H, iron), p.X, 0.11, -p.Y), p, 0.75))
        this.scene.add(this.shade(place(box(p.W * 0.4, 0.3, p.H * 0.55, iron), p.X, 0.37, -p.Y), p, 0.75))
        this.scene.add(this.shade(place(box(p.W, 0.2, p.H * 0.8, face), p.X, 0.62, -p.Y), p, 0.75))
        const horn = new THREE.Mesh(new THREE.ConeGeometry(0.16, 0.42, 6), face)
        horn.position.set(p.X + p.W / 2 + 0.2, 0.62, -p.Y)
        horn.rotation.z = -Math.PI / 2
        this.scene.add(horn)
        this.scene.add(place(box(0.32, 0.04, 0.22, glow('#ff8a2a', 1.5)), p.X - 0.1, 0.74, -p.Y))
        continue
      }
      const material = block.clone()
      material.transparent = true
      // The colosseum: square blocks are bronze-capped pillars, the rest rubble.
      const rubble = colosseum && p.W !== p.H
      if (colosseum) material.color.set(rubble ? '#9a8a74' : '#d8b888')
      if (rubble) {
        // A heap: a few stones of different sizes, not one slab.
        for (let i = 0; i < 5; i++) {
          const sx = p.W * (0.25 + 0.2 * ((i * 0.37) % 1))
          const sz = p.H * (0.3 + 0.25 * ((i * 0.61) % 1))
          const sh = 0.3 + 0.35 * ((i * 0.83) % 1)
          const stone = box(sx, sh, sz, new THREE.MeshLambertMaterial({ color: i % 2 ? '#a8977e' : '#857560' }))
          this.scene.add(this.shade(place(stone, p.X + (((i * 0.53) % 1) - 0.5) * p.W * 0.6, sh / 2, -(p.Y + (((i * 0.29) % 1) - 0.5) * p.H * 0.5)), p, sh))
        }
        continue
      }
      if (forge) material.color.set('#5a4a44') // the anvil
      if (oasis) material.color.set('#b89a6a') // the statues
      if (cave) material.color.set('#6a6e70') // the boulders
      const tall = colosseum ? (rubble ? 0.7 : 1.6) : forge ? 0.8 : oasis ? 1.4 : cave ? 1.0 : h
      const mesh = place(box(p.W, tall, p.H, material), p.X, tall / 2, -p.Y) as THREE.Mesh
      this.scene.add(mesh)
      this.blocks.push({ mesh, material, X: p.X, Y: p.Y, W: p.W, H: p.H, h: tall })
      if (colosseum) {
        // Sandstone pillars: a bronze base, a gold band at the top, a lit cap.
        const bronze = new THREE.MeshLambertMaterial({ color: '#c08a3a' })
        this.scene.add(this.shade(place(box(p.W + 0.2, 0.15, p.H + 0.2, bronze), p.X, 0.075, -p.Y), p, 0.2))
        this.scene.add(this.shade(place(box(p.W + 0.04, 0.14, p.H + 0.04, glow('#ffd27a', 0.7)), p.X, tall - 0.2, -p.Y), p, tall))
        this.scene.add(place(box(p.W * 0.7, 0.06, p.H * 0.7, glow('#fff0c0', 0.9)), p.X, tall + 0.03, -p.Y))
        continue
      }
      if (!rubble && !cave) this.scene.add(place(box(p.W * 0.6, 0.1, p.H * 0.6, glow(pit ? '#b58cff' : forge ? '#ff7a2a' : '#c9a15a', pit ? 1.4 : forge ? 1.2 : 0.6)), p.X, tall + 0.05, -p.Y))
    }

    // Holes: the floor is gone — a faint rim glows at the edge; on the
    // water maps they are water, waves drifting with glints on top.
    // The colosseum's pits bristle with spikes; the forge's are lava, bright
    // and crusted, its rim glowing hot.
    const dark = forge
      ? glow('#e0441a', 1.3)
      : new THREE.MeshBasicMaterial({ color: docks ? '#0e1c2c' : bilge ? '#1c4d72' : colosseum ? '#140c08' : oasis ? '#0e3a4a' : cave ? '#2fa8a0' : '#05030a' })
    this.ground = forge ? 'lava' : colosseum ? 'spikes' : pit ? 'void' : docks || bilge || oasis || cave ? 'water' : 'floor'
    if (forge) this.lava = dark as THREE.MeshBasicMaterial
    const rim =
      docks || bilge
        ? glow('#3f7fb0', 0.6)
        : colosseum
          ? glow('#8a5a2a', 0.5)
          : forge
            ? glow('#ffb347', 1.1)
            : oasis
              ? glow('#4fc3d0', 0.6)
              : cave
                ? glow('#7fe0d0', 0.6)
                : glow('#7a4fd1', 0.9)
    const spike = new THREE.MeshLambertMaterial({ color: '#b0b2b8' })
    const crust = new THREE.MeshBasicMaterial({ color: '#5a1a08' })
    // Water that looks like water (the user, 2026-12-08): a pixel texture
    // of waves — a base, deeper patches, light crests and foam flecks — in
    // each map's own blue, one tile per 2 m, drifting slowly (tickFx).
    const sea: Record<string, [string, string, string, string]> = {
      docks: ['#1f5578', '#173f5c', '#6fb0d8', '#d8f0ff'],
      bilge: ['#1f6a7a', '#174f5c', '#6fd0c8', '#e0fff8'],
      oasis: ['#2a8fa8', '#1f6f88', '#8fe0f0', '#f0ffff'],
      cave: ['#2fa8a0', '#238880', '#8fe8dc', '#f0fffc'],
    }
    const palette = sea[docks ? 'docks' : bilge ? 'bilge' : oasis ? 'oasis' : 'cave']
    const waves =
      this.ground === 'water'
        ? canvasTexture(16, (ctx, rand) => {
            // Coarse on purpose: the scene renders at a low resolution, and
            // finer waves blurred into one flat colour.
            const [base, deep, crest, foam] = palette
            ctx.fillStyle = base
            ctx.fillRect(0, 0, 16, 16)
            ctx.fillStyle = deep
            for (let i = 0; i < 14; i++) ctx.fillRect(Math.floor(rand() * 16), Math.floor(rand() * 16), 2, 1)
            // Crests: little arcs, two rows, staggered.
            ctx.fillStyle = crest
            for (const [x, y] of [[1, 4], [9, 5], [5, 12], [12, 13]])
              for (const [dx, dy] of [[0, 0], [1, -1], [2, -1], [3, 0]]) ctx.fillRect((x + dx) % 16, y + dy, 1, 1)
            ctx.fillStyle = foam
            for (let i = 0; i < 2; i++) ctx.fillRect(Math.floor(rand() * 16), Math.floor(rand() * 16), 1, 1)
          }, 7)
        : null
    if (waves) waves.minFilter = THREE.NearestFilter // no mipmaps: the pixels stay
    const side = new THREE.MeshBasicMaterial({ color: palette[1] })
    for (const h of holes ?? []) {
      let surface: THREE.Material | THREE.Material[] = dark
      if (waves) {
        const map = waves.clone()
        map.minFilter = THREE.NearestFilter
        map.needsUpdate = true
        map.repeat.set(h.W / 2, h.H / 2)
        this.waters.push(map)
        // The waves on the top face only; the sides (+x −x, top, bottom,
        // +z −z) the deep colour, or the texture stretched down them.
        const top = new THREE.MeshBasicMaterial({ map })
        surface = [side, side, top, side, side, side]
      }
      const water = new THREE.Mesh(new THREE.BoxGeometry(h.W, 0.3, h.H), surface)
      this.scene.add(place(water, h.X, -0.05, -h.Y))
      this.scene.add(place(box(h.W + 0.16, 0.02, h.H + 0.16, rim), h.X, 0.012, -h.Y))
      if (colosseum) {
        // A spike pit: a bed of iron spikes on a rust-red floor, a bone or two.
        this.scene.add(place(box(h.W - 0.2, 0.02, h.H - 0.2, new THREE.MeshBasicMaterial({ color: '#2e1410' })), h.X, -0.04, -h.Y))
        for (const dx of [-0.6, -0.2, 0.2, 0.6])
          for (const dy of [-0.6, -0.2, 0.2, 0.6]) {
            const tallSpike = (dx + dy) % 0.8 === 0
            this.scene.add(place(new THREE.Mesh(new THREE.ConeGeometry(0.09, tallSpike ? 0.6 : 0.42, 4), spike), h.X + dx, tallSpike ? 0.2 : 0.11, -(h.Y + dy)))
          }
        this.scene.add(place(box(0.5, 0.06, 0.12, new THREE.MeshLambertMaterial({ color: '#e8e0cc' })), h.X + 0.3, 0.02, -(h.Y - 0.4), 0.6))
      }
      if (this.ground === 'water')
        // Glints on the water, blinking in turn (drawProps).
        for (let i = 0; i < Math.round((h.W * h.H) / 3); i++) {
          const gx = h.X + (((i * 0.618 + 0.11) % 1) - 0.5) * (h.W - 0.5)
          const gy = h.Y + (((i * 0.382 + 0.43) % 1) - 0.5) * (h.H - 0.5)
          const glint = place(box(0.16, 0.02, 0.08, new THREE.MeshBasicMaterial({ color: '#e8f8ff', transparent: true, opacity: 0.6 })), gx, 0.1, -gy)
          this.sparkles.push(glint)
          this.scene.add(glint)
        }
      if (forge)
        // Dark crust plates drifting on the lava.
        for (let i = 0; i < Math.round(h.W * h.H); i++) {
          const cx = h.X + (((i * 0.618) % 1) - 0.5) * (h.W - 0.6)
          const cy = h.Y + (((i * 0.382 + 0.27) % 1) - 0.5) * (h.H - 0.6)
          this.scene.add(place(box(0.35, 0.02, 0.25, crust), cx, 0.105, -cy))
        }
    }
    // The crab's cage, set into the wall: a dark box with bronze bars.
    for (const [cx, cy] of start.cages ?? []) {
      // A side wall's cage opens along x, a top or bottom one along y.
      const side = Math.abs(cx) >= width / 2 - 0.01
      const inward = side ? (cx > 0 ? -1 : 1) : cy > 0 ? -1 : 1 // the open side faces the arena
      const dark = new THREE.MeshLambertMaterial({ color: '#2a2018' })
      const bronze = new THREE.MeshLambertMaterial({ color: '#c08a3a' })
      if (side) {
        this.scene.add(place(box(1.2, 1.3, 2.2, dark), cx - inward * 0.2, 0.65, -cy))
        for (const dy of [-0.8, -0.4, 0, 0.4, 0.8]) this.scene.add(place(box(0.08, 1.2, 0.08, bronze), cx + inward * 0.5, 0.6, -(cy + dy)))
        this.scene.add(place(box(0.1, 0.1, 2.2, bronze), cx + inward * 0.5, 1.25, -cy))
      } else {
        this.scene.add(place(box(2.2, 1.3, 1.2, dark), cx, 0.65, -(cy - inward * 0.2)))
        for (const dx of [-0.8, -0.4, 0, 0.4, 0.8]) this.scene.add(place(box(0.08, 1.2, 0.08, bronze), cx + dx, 0.6, -(cy + inward * 0.5)))
        this.scene.add(place(box(2.2, 0.1, 0.1, bronze), cx, 1.25, -(cy + inward * 0.5)))
      }
    }

    // Bridges: plank decks on posts, a hand rail each side.
    const plank = new THREE.MeshLambertMaterial({ color: '#8a6a44' })
    this.decks = []
    for (const b of start.bridges ?? []) {
      const w = b.W + 1.2
      const h = b.H + 0.4
      this.decks.push({ X: b.X, Y: b.Y, W: w, H: h })
      this.scene.add(place(box(w, 0.14, h, plank), b.X, 0.07, -b.Y))
      // The rails run along the deck's long edges (arena.Map.Rails: the
      // same rule keeps players on the deck); each fades behind a puppet.
      const alongX = w >= h
      for (const side of [-1, 1]) {
        const rx = alongX ? b.X : b.X + (side * w) / 2
        const ry = alongX ? b.Y + (side * h) / 2 : b.Y
        const rail = alongX ? box(w, 0.06, 0.08, plank) : box(0.08, 0.06, h, plank)
        this.scene.add(this.shade(place(rail, rx, 0.45, -ry), { X: rx, Y: ry, W: alongX ? w : 0.08, H: alongX ? 0.08 : h }, 0.5))
        const posts = Math.max(2, Math.round((alongX ? w : h) / 1.2))
        for (let i = 0; i < posts; i++) {
          const t = -0.5 + i / (posts - 1)
          const px = alongX ? b.X + t * (w - 0.1) : rx
          const py = alongX ? ry : b.Y + t * (h - 0.1)
          this.scene.add(place(box(0.08, 0.5, 0.08, plank), px, 0.25, -py))
        }
      }
    }

    const colors = seatColors(start.players)
    for (const seat of start.players) this.puppets.set(seat.id, this.makePuppet(seat, colors.get(seat.id)!))
  }

  // fit backs the camera off just enough for the whole arena to fill the
  // frame (the user, 2026-12-06: "o mapa tá muito pequeno"), from a fixed
  // isometric-ish angle, at any aspect.
  private fit(width: number, height: number) {
    const camera = this.camera
    camera.fov = 30
    const dir = new THREE.Vector3(0, 1.15, 0.85).normalize() // the view's elevation
    const half = THREE.MathUtils.degToRad(camera.fov / 2)
    const tanV = Math.tan(half)
    const tanH = tanV * camera.aspect
    // Half-extents to fit, with a margin: the width as is; the depth
    // foreshortened by the elevation, plus the walls' and sprites' height.
    const margin = 1.08
    const halfW = (width / 2 + 0.6) * margin
    const halfD = ((height / 2 + 0.6) * dir.y + 1.2) * margin
    const distance = Math.max(halfW / tanH, halfD / tanV)
    camera.position.copy(dir).multiplyScalar(distance)
    camera.position.z += 0.3
    camera.lookAt(0, 0.3, -0.3)
    camera.updateProjectionMatrix()
  }

  private buildZone() {
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.Float32BufferAttribute(new Array(8 * 3).fill(0), 3))
    const line = new THREE.LineSegments(g, new THREE.LineBasicMaterial({ color: '#f07878' }))
    line.visible = false
    return line
  }

  // A player: a little figure in their colour (the user, 2026-12-07: "um
  // bonequinho genérico da cor com o ícone do champ") — a body and two
  // feet — with the champion's icon as its head, a ring in their colour on
  // the floor (the hitbox), a shadow, and the slash arc.
  private makePuppet(seat: Seat, hex: string): Puppet {
    const color = new THREE.Color(hex)
    const group = new THREE.Group()
    const cloth = new THREE.MeshLambertMaterial({ color })
    const body = place(box(0.5, 0.55, 0.3, cloth), 0, 0.5, 0)
    const feetL = place(box(0.18, 0.16, 0.26, cloth), -0.14, 0.08, 0)
    const feetR = place(box(0.18, 0.16, 0.26, cloth), 0.14, 0.08, 0)
    group.add(body, feetL, feetR)
    const icon = new THREE.Sprite(new THREE.SpriteMaterial({ map: roundIcon(seat.champion, color), transparent: true }))
    icon.scale.setScalar(0.8) // the head
    icon.position.y = 1.15
    const ring = new THREE.Mesh(new THREE.RingGeometry(0.5, 0.58, 24), new THREE.MeshBasicMaterial({ color, side: THREE.DoubleSide, transparent: true }))
    ring.rotation.x = -Math.PI / 2
    ring.position.y = 0.02
    const shadow = new THREE.Mesh(new THREE.CircleGeometry(0.38, 16), new THREE.MeshBasicMaterial({ color: '#0b0e0a', transparent: true, opacity: 0.5 }))
    shadow.rotation.x = -Math.PI / 2
    shadow.position.y = 0.015
    const slash = new THREE.Mesh(new THREE.RingGeometry(0.6, 1.2, 16, 1, 0, Math.PI * 0.9), new THREE.MeshBasicMaterial({ color: '#ffffff', side: THREE.DoubleSide }))
    slash.rotation.x = -Math.PI / 2
    slash.position.y = 0.05
    slash.visible = false
    // The boomerang in hand: a small cross at the hip, on the aim side,
    // so a glance tells who can throw (the user, 2026-12-07: "tô sentindo
    // falta de saber se o boomerang tá com o player").
    const held = new THREE.Mesh(new THREE.BoxGeometry(0.45, 0.06, 0.12), new THREE.MeshBasicMaterial({ color }))
    held.add(new THREE.Mesh(new THREE.BoxGeometry(0.12, 0.06, 0.45), new THREE.MeshBasicMaterial({ color })))
    held.position.set(0.55, 0.55, 0)
    // Garen's spin: three blades whirling at hip height, a ring of light under them.
    const blades = new THREE.Group()
    for (let i = 0; i < 3; i++) {
      const blade = new THREE.Mesh(new THREE.BoxGeometry(2.2, 0.06, 0.14), new THREE.MeshBasicMaterial({ color: '#f4f0ff' }))
      blade.rotation.y = (i * Math.PI) / 3
      blades.add(blade)
    }
    const whirl = new THREE.Mesh(new THREE.RingGeometry(0.9, 1.25, 32), new THREE.MeshBasicMaterial({ color, transparent: true, opacity: 0.35, side: THREE.DoubleSide }))
    whirl.rotation.x = -Math.PI / 2
    blades.add(whirl)
    blades.position.y = 0.55
    blades.visible = false
    // A shield: a translucent bubble.
    const shield = new THREE.Mesh(new THREE.SphereGeometry(0.85, 12, 8), new THREE.MeshBasicMaterial({ color: '#9fd8ff', transparent: true, opacity: 0.16 }))
    shield.position.y = 0.7
    shield.visible = false
    // A burst of speed: pale streaks trailing from the feet (the user,
    // 2026-12-08: "um ventinho nos pés"), turned to trail the way it goes.
    const wind = new THREE.Group()
    const air = new THREE.MeshBasicMaterial({ color: '#eaf6ff', transparent: true, opacity: 0.7 })
    for (const [z, y, l] of [[-0.18, 0.06, 0.5], [0.18, 0.1, 0.42], [0, 0.22, 0.34]] as const) {
      const streak = box(l, 0.04, 0.05, air)
      streak.position.set(-0.35 - l / 2, y, z)
      wind.add(streak)
    }
    wind.visible = false
    group.add(icon, ring, shadow, slash, held, blades, shield, wind)
    this.scene.add(group)
    const fading: THREE.Material[] = [icon.material, cloth, ring.material as THREE.Material]
    for (const m of fading) m.transparent = true
    return { group, icon, ring, shadow, slash, held, blades, shield, fading, color, body, feet: [feetL, feetR], wind, stride: 0, swing: 0, heading: [1, 0], last: [Number.NaN, Number.NaN] }
  }

  // deckAt: how high the floor is under a point — a boat's or a bridge's
  // deck, or the ground.
  private deckAt(x: number, y: number, next: StateMsg): number {
    const bt = next.boat
    if (bt && Math.abs(x - bt.x) <= bt.w / 2 && Math.abs(y - bt.y) <= bt.h / 2) return BOAT_DECK
    for (const d of this.decks) if (Math.abs(x - d.X) <= d.W / 2 && Math.abs(y - d.Y) <= d.H / 2) return BRIDGE_DECK
    return 0
  }

  // walk animates a puppet's step: the feet swing along the way it goes,
  // the lifted one rises, the body bobs; standing still, it all settles.
  // Reduced motion: no step.
  private walk(puppet: Puppet, x: number, y: number, alive: boolean, delta: number) {
    const [lx, ly] = puppet.last
    puppet.last = [x, y]
    const moved = Number.isNaN(lx) ? 0 : Math.hypot(x - lx, y - ly)
    const walking = this.motion && alive && moved > 0.002 && moved < 1 // a respawn jumps: no step
    if (walking) {
      puppet.stride += moved * 4.5
      puppet.heading = [(x - lx) / moved, (y - ly) / moved]
    }
    puppet.swing += ((walking ? 1 : 0) - puppet.swing) * Math.min(1, delta * 10)
    const s = Math.sin(puppet.stride)
    const reach = s * 0.13 * puppet.swing
    const [hx, hy] = puppet.heading
    const [left, right] = puppet.feet
    left.position.set(-0.14 + hx * reach, 0.08 + Math.max(0, s) * 0.07 * puppet.swing, -hy * reach)
    right.position.set(0.14 - hx * reach, 0.08 + Math.max(0, -s) * 0.07 * puppet.swing, hy * reach)
    puppet.body.position.y = 0.5 + Math.abs(s) * 0.04 * puppet.swing
  }

  private makeBoom(color: THREE.Color): Boom {
    const mesh = new THREE.Mesh(new THREE.BoxGeometry(0.7, 0.08, 0.2), new THREE.MeshBasicMaterial({ color }))
    const blade = new THREE.Mesh(new THREE.BoxGeometry(0.2, 0.08, 0.7), new THREE.MeshBasicMaterial({ color }))
    mesh.add(blade)
    this.scene.add(mesh)
    return { mesh, color }
  }

  // A state from the server: becomes the target; the previous one stays
  // as the start of the interpolation.
  push(state: StateMsg) {
    this.prev = this.next ?? state
    this.next = state
    this.nextAt = performance.now()
  }

  dispose() {
    cancelAnimationFrame(this.frame)
    this.observer.disconnect()
    disposeTree(this.scene)
    this.pixel.dispose()
    this.canvas.remove()
  }

  // World point under a client position (x right, z toward the camera),
  // as the arena's (x, y) with y up the screen.
  pick(clientX: number, clientY: number): [number, number] | null {
    const rect = this.canvas.getBoundingClientRect()
    const ndc = new THREE.Vector2(((clientX - rect.left) / rect.width) * 2 - 1, -((clientY - rect.top) / rect.height) * 2 + 1)
    const ray = new THREE.Raycaster()
    ray.setFromCamera(ndc, this.camera)
    const hit = new THREE.Vector3()
    if (!ray.ray.intersectPlane(new THREE.Plane(new THREE.Vector3(0, 1, 0), -0.9), hit)) return null
    return [hit.x, -hit.z]
  }

  private readonly tick = (now: number) => {
    this.frame = requestAnimationFrame(this.tick)
    const delta = Math.min(0.1, (now - this.last) / 1000)
    this.last = now
    if (this.prev && this.next) this.draw(now, delta)
    this.pixel.render(this.scene, this.camera)
  }

  private draw(now: number, delta: number) {
    const prev = this.prev!
    const next = this.next!
    // One tick behind the latest state, so there is always something to
    // interpolate toward; without motion, snap to the latest.
    const k = this.motion ? Math.min(1, Math.max(0, (now - this.nextAt) / (TICK * 1000))) : 1
    const byId = new Map(prev.players.map((p) => [p.id, p]))
    // A block fades to a third while any live player stands where it
    // would hide them: just behind it (farther from the camera, which
    // looks from -y), within its width.
    for (const b of this.blocks) {
      const shade = b.h * 0.8 // how far behind the block its top hides the floor
      const hidden = next.players.some((p) => p.alive && Math.abs(p.x - b.X) < b.W / 2 + 0.55 && p.y > b.Y && p.y < b.Y + b.H / 2 + shade + 0.4)
      const want = hidden ? 0.35 : 1
      b.material.opacity += (want - b.material.opacity) * Math.min(1, delta * 12)
    }
    for (const p of next.players) {
      const puppet = this.puppets.get(p.id)
      if (!puppet) continue
      const from = byId.get(p.id) ?? p
      const x = from.x + (p.x - from.x) * k
      const y = from.y + (p.y - from.y) * k
      // On a bridge or the tide cave's boat the puppet stands on the deck
      // (it sank into the planks: the user, 2026-12-08).
      puppet.group.position.set(x, this.deckAt(x, y, next), -y)
      puppet.group.visible = p.alive
      this.walk(puppet, x, y, p.alive, delta)
      // The wind trails behind the way it goes and flickers along.
      puppet.wind.visible = !!p.rush
      if (p.rush) {
        const [hx, hy] = puppet.heading
        puppet.wind.rotation.y = Math.atan2(hy, hx)
        if (this.motion) for (const [i, streak] of puppet.wind.children.entries()) streak.position.x = -0.4 - ((now / 120 + i * 0.33) % 1) * 0.35
      }
      puppet.ring.scale.setScalar(p.holding ? 1 : 0.8)
      // A blow on its way out of stealth: the ring flashes white till it lands.
      const ringColor = (puppet.ring.material as THREE.MeshBasicMaterial).color
      if (p.windup) ringColor.set(Math.floor(now / 90) % 2 ? '#ffffff' : '#ff5a5a')
      ;(puppet.ring.material as THREE.MeshBasicMaterial).opacity = p.holding ? 1 : 0.45
      puppet.held.visible = p.holding
      puppet.held.position.set(Math.cos(p.dir) * 0.55, 0.55, -Math.sin(p.dir) * 0.55)
      if (this.motion) puppet.held.rotation.y = now / 400
      // Garen's spin: the blades whirl and the body turns with them.
      puppet.slash.visible = p.slash && !p.spin
      puppet.blades.visible = !!p.spin
      if (p.spin) {
        puppet.blades.rotation.y = now / 25
        puppet.group.rotation.y = now / 50
      } else {
        puppet.group.rotation.y = 0
      }
      // A banana slip: the puppet keels back; slowed after, its ring blinks yellow.
      puppet.group.rotation.z = p.slipping ? -0.6 : 0
      const ringMat = puppet.ring.material as THREE.MeshBasicMaterial
      if (p.slow) ringMat.color.set(Math.floor(now / 150) % 2 ? '#ffe066' : '#ffffff')
      else if (!p.windup) ringMat.color.copy(puppet.color)
      // A shield: the bubble breathes. Stealth: gone for the others, faded
      // for the one who cast it (the user, 2026-12-07).
      const stealthy = !!p.stealth
      const mine = this.viewer === p.id
      puppet.group.visible = p.alive && (!stealthy || mine || this.viewer === undefined)
      const alpha = stealthy ? (mine ? 0.35 : 0) : 1
      // The bubble goes with the body: never a shield floating where an
      // unseen Kai'Sa stands (the user, 2026-12-07).
      puppet.shield.visible = !!p.shield && alpha > 0
      if (p.shield) puppet.shield.scale.setScalar(1 + 0.05 * Math.sin(now / 120))
      for (const m of puppet.fading) m.opacity = alpha * (m === puppet.icon.material && p.dashing ? 0.45 : 1)
      if (!stealthy && !p.dashing) puppet.icon.material.opacity = 1
      puppet.slash.rotation.z = p.dir - Math.PI * 0.45
      if (this.motion && p.alive) puppet.icon.position.y = 1.15 + Math.sin(now / 180 + p.id) * 0.03
    }
    // Boomerangs: keyed by owner (one each); spun by time.
    const seen = new Set<number>()
    const prevBooms = new Map(prev.boomerangs.map((b) => [b.owner, b]))
    for (const b of next.boomerangs) {
      seen.add(b.owner)
      let boom = this.booms.get(b.owner)
      if (!boom) {
        boom = this.makeBoom(this.puppets.get(b.owner)?.color ?? new THREE.Color('#e8e2dc'))
        this.booms.set(b.owner, boom)
      }
      const from = prevBooms.get(b.owner) ?? b
      boom.mesh.position.set(from.x + (b.x - from.x) * k, b.stopped ? 0.12 : 0.8, -(from.y + (b.y - from.y) * k))
      boom.mesh.scale.setScalar(b.big ? 1.6 : 1) // Sivir's shielded throw
      if (this.motion && !b.stopped) boom.mesh.rotation.y += delta * 18
      // Fallen: grey, a thing on the floor.
      const tint = b.stopped ? FALLEN : boom.color
      ;(boom.mesh.material as THREE.MeshBasicMaterial).color.copy(tint)
      for (const blade of boom.mesh.children) ((blade as THREE.Mesh).material as THREE.MeshBasicMaterial).color.copy(tint)
    }
    for (const [owner, boom] of this.booms) {
      if (!seen.has(owner)) {
        this.scene.remove(boom.mesh)
        this.booms.delete(owner)
      }
    }
    this.drawProps(next, now)
    if (next !== this.lastEvents) {
      this.lastEvents = next
      for (const e of next.events ?? []) {
        if (e.kind !== 'kill' && e.kind !== 'fall') continue
        const p = next.players.find((q) => q.id === e.player)
        if (p) this.death(p.x, p.y, e.kind === 'fall' ? this.ground : (e.cause ?? 'slash'))
      }
    }
    this.tickFx(delta, now)
    // Sudden death's zone: a red rectangle closing in.
    this.zone.visible = next.phase === 'sudden'
    if (this.zone.visible) {
      const w = next.halfW
      const h = next.halfH
      const pos = this.zone.geometry.getAttribute('position') as THREE.BufferAttribute
      const corners = [
        [-w, -h], [w, -h], [w, -h], [w, h], [w, h], [-w, h], [-w, h], [-w, -h],
      ]
      corners.forEach(([x, y], i) => pos.setXYZ(i, x, 0.06, -y))
      pos.needsUpdate = true
    }
  }

  // What the specials leave behind: shrooms (a cap in the owner's colour),
  // rockets (a bright stick), beams (a thin line while warning, a wide
  // bright one when fired). Keyed by kind and id; gone when the state
  // drops them.
  private drawProps(next: StateMsg, now: number) {
    const live = new Set<string>()
    for (const m of next.shrooms ?? []) {
      // A shroom is Teemo's secret: a playing viewer sees only their own,
      // except in its first second, when everyone sees it planted.
      if (this.viewer !== undefined && m.owner !== this.viewer && !m.fresh) continue
      const key = `shroom-${m.id}`
      live.add(key)
      let obj = this.props.get(key)
      if (!obj) {
        // A mushroom: a pale stem, a red cap with white spots.
        const g = new THREE.Group()
        const stem = new THREE.Mesh(new THREE.CylinderGeometry(0.12, 0.16, 0.3, 8), new THREE.MeshLambertMaterial({ color: '#efe3c8' }))
        stem.position.y = 0.15
        const cap = new THREE.Mesh(new THREE.SphereGeometry(0.36, 12, 8, 0, Math.PI * 2, 0, Math.PI / 2), new THREE.MeshLambertMaterial({ color: '#d8392b' }))
        cap.position.y = 0.26
        cap.scale.y = 0.7
        g.add(stem, cap)
        for (const [dx, dz] of [[0.16, 0.1], [-0.14, 0.14], [0.02, -0.2], [-0.05, 0.02]] as const) {
          const spot = new THREE.Mesh(new THREE.SphereGeometry(0.06, 6, 4), new THREE.MeshBasicMaterial({ color: '#fff6ea' }))
          spot.position.set(dx, 0.26 + 0.7 * Math.sqrt(Math.max(0, 0.36 * 0.36 - dx * dx - dz * dz)) + 0.01, dz)
          g.add(spot)
        }
        obj = g
        this.scene.add(obj)
        this.props.set(key, obj)
      }
      obj.position.set(m.x, 0, -m.y)
    }
    // The crab: a green shell on dark legs, two yellow claws up front, and
    // the C4 strapped on its back — red bricks with a white dial that
    // blinks faster as the fuse runs down.
    if (next.crab) {
      const c = next.crab
      live.add('crab')
      let obj = this.props.get('crab')
      if (!obj) {
        const g = new THREE.Group()
        g.add(place(box(0.9, 0.42, 0.7, new THREE.MeshLambertMaterial({ color: '#3f8a6a' })), 0, 0.36, 0))
        g.add(place(box(0.6, 0.18, 0.5, new THREE.MeshLambertMaterial({ color: '#2d6a50' })), 0, 0.62, 0))
        for (const side of [-1, 1]) {
          g.add(place(new THREE.Mesh(new THREE.ConeGeometry(0.1, 0.4, 4), new THREE.MeshLambertMaterial({ color: '#e8e05a' })), 0.5, 0.5, side * 0.28))
          for (const lx of [-0.3, 0, 0.3]) g.add(place(box(0.12, 0.14, 0.12, new THREE.MeshLambertMaterial({ color: '#1e2a26' })), lx, 0.07, side * 0.42))
        }
        const c4 = new THREE.Group()
        c4.name = 'c4'
        c4.add(place(box(0.44, 0.26, 0.3, new THREE.MeshLambertMaterial({ color: '#b81e1e' })), 0, 0.84, 0))
        c4.add(place(box(0.5, 0.06, 0.34, new THREE.MeshLambertMaterial({ color: '#1a1a1a' })), 0, 0.84, 0))
        const dial = place(box(0.2, 0.2, 0.06, new THREE.MeshBasicMaterial({ color: '#ffffff' })), 0, 0.86, -0.18)
        dial.name = 'dial'
        c4.add(dial)
        g.add(c4)
        this.scene.add(g)
        this.props.set('crab', g)
        obj = g
      }
      obj.position.set(c.x, 0, -c.y)
      obj.rotation.y = -c.dir
      const dial = obj.getObjectByName('dial') as THREE.Mesh
      const mat = dial.material as THREE.MeshBasicMaterial
      if (c.armed) {
        const rate = 60 + 260 * (c.fuse ?? 0) // blinks faster near the end
        mat.color.set(Math.floor(now / rate) % 2 ? '#ff2a2a' : '#ffffff')
        if (this.motion) obj.position.y = 0.03 * Math.sin(now / 25)
      } else {
        mat.color.set('#ffffff')
        if (this.motion) obj.position.y = 0.04 * Math.abs(Math.sin(now / 160))
      }
    }
    // The tide cave's boat: a plank deck in a darker hull with a rim, its
    // top at BOAT_DECK, where the puppets aboard stand.
    if (next.boat) {
      const bt = next.boat
      live.add('boat')
      let obj = this.props.get('boat')
      if (!obj) {
        const g = new THREE.Group()
        const hull = new THREE.MeshLambertMaterial({ color: '#5a3a1e' })
        const deck = new THREE.MeshLambertMaterial({ color: '#9a6e40' })
        g.add(place(box(bt.w, 0.2, bt.h, hull), 0, BOAT_DECK - 0.12, 0))
        g.add(place(box(bt.w - 0.24, 0.04, bt.h - 0.24, deck), 0, BOAT_DECK - 0.02, 0))
        for (const side of [-1, 1]) g.add(place(box(bt.w, 0.12, 0.1, hull), 0, BOAT_DECK + 0.04, (side * (bt.h - 0.1)) / 2))
        for (const side of [-1, 1]) g.add(place(box(0.1, 0.12, bt.h, hull), (side * (bt.w - 0.1)) / 2, BOAT_DECK + 0.04, 0))
        this.scene.add(g)
        this.props.set('boat', g)
        obj = g
      }
      obj.position.set(bt.x, 0, -bt.y)
    }
    // The alley's trash cans: a dark drum with a lighter lid and a dent.
    for (const c of next.cans ?? []) {
      const key = `can-${c.id}`
      live.add(key)
      if (!this.props.get(key)) {
        const g = new THREE.Group()
        g.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.42, 0.4, 0.95, 10), new THREE.MeshLambertMaterial({ color: '#4a4f52' })), 0, 0.475, 0))
        g.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.46, 0.46, 0.1, 10), new THREE.MeshLambertMaterial({ color: '#6a7074' })), 0, 1.0, 0))
        g.add(place(box(0.5, 0.06, 0.08, new THREE.MeshLambertMaterial({ color: '#2a2e30' })), 0, 0.55, 0.42))
        g.position.set(c.x, 0, -c.y)
        this.scene.add(g)
        this.props.set(key, g)
        this.shade(g.children[0] as THREE.Mesh, { X: c.x, Y: c.y, W: 0.9, H: 0.9 }, 1.05)
      }
    }
    // Banana peels: three yellow strips splayed on the floor.
    for (const pe of next.peels ?? []) {
      const key = `peel-${pe.id}`
      live.add(key)
      let obj = this.props.get(key)
      if (!obj) {
        const g = new THREE.Group()
        const yellow = new THREE.MeshLambertMaterial({ color: '#f2d64b' })
        for (const [a, l] of [[0, 0.5], [2.2, 0.42], [-2.2, 0.42]] as const) g.add(place(box(l, 0.05, 0.14, yellow), Math.cos(a) * l * 0.4, 0.03, -Math.sin(a) * l * 0.4, a))
        g.add(place(box(0.16, 0.08, 0.16, new THREE.MeshLambertMaterial({ color: '#8a6a1a' })), 0, 0.04, 0))
        this.scene.add(g)
        this.props.set(key, g)
        obj = g
      }
      obj.position.set(pe.x, 0, -pe.y)
    }
    // Void rifts: a purple ring on the floor that tightens as the burst nears.
    for (const r of next.rifts ?? []) {
      const key = `rift-${r.id}`
      live.add(key)
      let obj = this.props.get(key)
      if (!obj) {
        const g = new THREE.Group()
        const ring = new THREE.Mesh(new THREE.RingGeometry(r.r - 0.12, r.r, 28), new THREE.MeshBasicMaterial({ color: '#b58cff', transparent: true, opacity: 0.9, side: THREE.DoubleSide }))
        ring.rotation.x = -Math.PI / 2
        ring.position.y = 0.02
        const core = new THREE.Mesh(new THREE.CircleGeometry(r.r, 28), new THREE.MeshBasicMaterial({ color: '#4a2a8a', transparent: true, opacity: 0.25 }))
        core.rotation.x = -Math.PI / 2
        core.position.y = 0.016
        core.name = 'core'
        g.add(ring, core)
        this.scene.add(g)
        this.props.set(key, g)
        obj = g
      }
      obj.position.set(r.x, 0, -r.y)
      const k = 1 - Math.max(0, r.left) / 3
      const core = obj.getObjectByName('core') as THREE.Mesh
      ;(core.material as THREE.MeshBasicMaterial).opacity = 0.2 + 0.6 * k
      if (this.motion) obj.rotation.y = now / 400
    }
    // The forge's crossings: a glowing rim while warned, lava while closed.
    for (const g of next.gates ?? []) {
      if (g.phase === 'open') continue
      const key = `gate-${g.id}`
      live.add(key)
      let obj = this.props.get(key)
      if (!obj) {
        const grp = new THREE.Group()
        const rim = new THREE.Mesh(new THREE.BoxGeometry(g.w + 0.2, 0.04, g.h + 0.2), new THREE.MeshBasicMaterial({ color: '#ffb347', transparent: true, opacity: 0.8 }))
        rim.position.y = 0.02
        rim.name = 'rim'
        const lava = place(box(g.w, 0.3, g.h, glow('#e0441a', 1.3)), 0, -0.05, 0)
        lava.name = 'lava'
        grp.add(rim, lava)
        grp.position.set(g.x, 0, -g.y)
        this.scene.add(grp)
        this.props.set(key, grp)
        obj = grp
      }
      const rim = obj.getObjectByName('rim') as THREE.Mesh
      const lava = obj.getObjectByName('lava') as THREE.Mesh
      rim.visible = g.phase === 'warn'
      lava.visible = g.phase === 'closed'
      ;(rim.material as THREE.MeshBasicMaterial).opacity = 0.4 + 0.5 * Math.abs(Math.sin(now / 120))
    }
    // The treasure: a pile of gold coins on a gold ring, a glint bobbing over it.
    if (next.treasure) {
      const tr = next.treasure
      live.add('treasure')
      let obj = this.props.get('treasure')
      if (!obj) {
        const g = new THREE.Group()
        const gold = new THREE.MeshLambertMaterial({ color: '#f2c14e' })
        const dark = new THREE.MeshLambertMaterial({ color: '#b8862a' })
        for (const [dx, dz, h] of [[0, 0, 0.3], [-0.22, 0.12, 0.18], [0.2, -0.1, 0.22], [0.08, 0.22, 0.14], [-0.12, -0.2, 0.16]] as const)
          g.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.16, 0.16, h, 10), h > 0.2 ? gold : dark), dx, h / 2, dz))
        const shine = place(box(0.12, 0.12, 0.12, glow('#fff0b0', 1.6)), 0, 0.42, 0)
        shine.name = 'shine'
        g.add(shine)
        g.scale.setScalar(1.7) // a pile you see from across the map
        const mark = new THREE.Mesh(new THREE.RingGeometry(0.45, 0.55, 24), glow('#f2c14e', 1.2))
        mark.rotation.x = -Math.PI / 2
        mark.position.y = 0.012
        g.add(mark)
        g.position.set(tr.x, 0, -tr.y)
        this.scene.add(g)
        this.props.set('treasure', g)
        obj = g
      }
      const shine = obj.getObjectByName('shine')!
      shine.visible = Math.floor(now / 400) % 2 === 0
      if (this.motion) shine.position.y = 0.42 + Math.sin(now / 300) * 0.05
    }
    // Shurima's spiked ball (after Rammus rolled up): a red-orange shell
    // that rolls like a tyre (the user, 2026-12-08: "girar tipo um pneu") —
    // gold treads and spikes round its axle, turning with the ground it
    // covers; it rises out of the sand and sinks back, a ring of sand round
    // it meanwhile.
    if (next.ball) {
      const bl = next.ball
      const key = `ball-${bl.id}`
      live.add(key)
      let obj = this.props.get(key)
      if (!obj) {
        const g = new THREE.Group()
        const roll = new THREE.Group()
        roll.name = 'roll'
        roll.add(new THREE.Mesh(new THREE.SphereGeometry(0.6, 12, 10), new THREE.MeshLambertMaterial({ color: '#c8462a' })))
        // Treads: gold rings round the axle (local z), the way a tyre's run.
        const band = new THREE.MeshLambertMaterial({ color: '#f0b040' })
        for (const a of [-0.55, 0, 0.55]) {
          const ring = new THREE.Mesh(new THREE.TorusGeometry(0.6 * Math.cos(a), 0.05, 4, 16), band)
          ring.position.z = 0.6 * Math.sin(a)
          roll.add(ring)
        }
        // Spikes on the middle tread, pointing out from the axle.
        const spike = new THREE.MeshLambertMaterial({ color: '#f4ead0' })
        for (let i = 0; i < 8; i++) {
          const a = (i / 8) * Math.PI * 2
          const cone = new THREE.Mesh(new THREE.ConeGeometry(0.09, 0.3, 4), spike)
          cone.position.set(Math.cos(a) * 0.68, Math.sin(a) * 0.68, 0)
          cone.rotation.z = a - Math.PI / 2 // the cone's tip (+y) outward
          roll.add(cone)
        }
        const sand = new THREE.Mesh(new THREE.RingGeometry(0.55, 0.95, 16), new THREE.MeshBasicMaterial({ color: '#d8aa6a', transparent: true, opacity: 0.8 }))
        sand.rotation.x = -Math.PI / 2
        sand.position.y = 0.02
        sand.name = 'sand'
        g.add(roll, sand)
        this.scene.add(g)
        this.props.set(key, g)
        obj = g
      }
      const roll = obj.getObjectByName('roll')!
      const sand = obj.getObjectByName('sand')!
      // Up out of the sand, rolling, then down again.
      const up = bl.phase === 'rise' ? 1 - bl.left / 1.0 : bl.phase === 'sink' ? bl.left / 0.8 : 1
      roll.position.y = -0.6 + 1.2 * Math.max(0, Math.min(1, up))
      sand.visible = bl.phase !== 'roll'
      obj.position.set(bl.x, 0, -bl.y)
      obj.rotation.y = bl.dir
      // Rolling, it turns on its axle at the ground speed (4 m/s on a 0.6 m
      // radius); rising or sinking it stays upright.
      roll.rotation.set(0, 0, this.motion && bl.phase === 'roll' ? -now / 150 : 0)
      // Sand kicked up (the user, 2026-12-08: "levantando areia enquanto
      // gira"): rolling, grains spray up behind it; rising or sinking, all
      // round it.
      if (this.motion && now - this.dustAt > 45) {
        this.dustAt = now
        this.dust(bl.x, bl.y, bl.phase === 'roll' ? bl.dir + Math.PI : undefined)
      }
    }
    for (const r of next.rockets ?? []) {
      const key = `rocket-${r.id}`
      live.add(key)
      let obj = this.props.get(key)
      if (!obj) {
        obj = place(box(0.6, 0.22, 0.22, glow('#ff6fc0', 0.9)), 0, 0.8, 0)
        this.scene.add(obj)
        this.props.set(key, obj)
      }
      obj.position.set(r.x, 0.8, -r.y)
    }
    for (const b of next.bolts ?? []) {
      const key = `bolt-${b.id}`
      live.add(key)
      let obj = this.props.get(key)
      if (!obj) {
        obj = place(box(0.55, 0.55, 0.55, glow('#9b6bff', 0.9)), 0, 0.7, 0)
        this.scene.add(obj)
        this.props.set(key, obj)
      }
      obj.position.set(b.x, 0.7, -b.y)
      if (this.motion) obj.rotation.y = now / 120
    }
    // Blasts: a ball of fire that swells and thins out while it lasts.
    for (const b of next.blasts ?? []) {
      const key = `blast-${b.id}`
      live.add(key)
      let obj = this.props.get(key)
      if (!obj) {
        // The flash: a ball of fire; then the fire: flames on a scorch mark.
        const g = new THREE.Group()
        const flash = new THREE.Group()
        flash.name = 'flash'
        flash.add(new THREE.Mesh(new THREE.SphereGeometry(1, 10, 8), new THREE.MeshBasicMaterial({ color: '#ffb347', transparent: true, opacity: 0.8 })))
        flash.add(new THREE.Mesh(new THREE.SphereGeometry(0.55, 8, 6), new THREE.MeshBasicMaterial({ color: '#fff2c0' })))
        const ring = new THREE.Mesh(new THREE.RingGeometry(0.9, 1.1, 24), new THREE.MeshBasicMaterial({ color: '#ff6a3d', side: THREE.DoubleSide, transparent: true, opacity: 0.7 }))
        ring.rotation.x = -Math.PI / 2
        flash.add(ring)
        const fire = new THREE.Group()
        fire.name = 'fire'
        const scorch = new THREE.Mesh(new THREE.CircleGeometry(1, 20), new THREE.MeshBasicMaterial({ color: '#1a0c06', transparent: true, opacity: 0.7 }))
        scorch.rotation.x = -Math.PI / 2
        scorch.position.y = 0.012
        fire.add(scorch)
        for (let i = 0; i < 7; i++) {
          const flame = new THREE.Mesh(new THREE.ConeGeometry(0.18, 0.6, 5), new THREE.MeshBasicMaterial({ color: i % 2 ? '#ff8c2b' : '#ffd166' }))
          const angle = (i / 7) * Math.PI * 2
          flame.position.set(Math.cos(angle) * 0.55, 0.3, Math.sin(angle) * 0.55)
          flame.userData.phase = i
          fire.add(flame)
        }
        g.add(flash, fire)
        g.userData.born = now
        this.scene.add(g)
        this.props.set(key, g)
        obj = g
      }
      obj.position.set(b.x, 0, -b.y)
      const flash = obj.getObjectByName('flash')!
      const fire = obj.getObjectByName('fire')!
      if (b.void && !obj.userData.tinted) {
        obj.userData.tinted = true
        for (const child of flash.children) ((child as THREE.Mesh).material as THREE.MeshBasicMaterial).color.set('#b58cff')
      }
      const age = Math.min(1, (now - (obj.userData.born as number)) / 450)
      flash.visible = !b.burn
      flash.position.y = 0.5
      flash.scale.setScalar(b.r * (0.4 + 0.8 * age))
      for (const child of flash.children) {
        const mat = (child as THREE.Mesh).material as THREE.MeshBasicMaterial
        if (mat.transparent) mat.opacity = 0.8 * (1 - age)
      }
      fire.visible = b.burn
      fire.scale.set(b.r * 0.8, 1, b.r * 0.8)
      if (b.burn && this.motion) {
        for (const flame of fire.children) {
          if (flame.userData.phase === undefined) continue
          flame.scale.y = 0.7 + 0.5 * Math.abs(Math.sin(now / 90 + (flame.userData.phase as number)))
          flame.position.y = 0.3 * flame.scale.y
        }
      }
    }
    for (const [key, obj] of this.props) {
      if (!live.has(key)) {
        this.scene.remove(obj)
        this.props.delete(key)
      }
    }
  }

  // dust throws a few sand grains from the ground at (x, y): backward
  // (toward angle `back`, arena radians) with a spread, or all round.
  private dust(x: number, y: number, back?: number) {
    const sand = ['#e8c88a', '#d8aa6a', '#c49a68']
    for (let i = 0; i < 3; i++) {
      const a = back === undefined ? Math.random() * Math.PI * 2 : back + (Math.random() - 0.5) * 1.4
      const sp = 1 + Math.random() * 1.5
      const mesh = box(0.12, 0.12, 0.12, new THREE.MeshBasicMaterial({ color: sand[i % sand.length], transparent: true }))
      mesh.position.set(x + Math.cos(a) * 0.5, 0.1, -(y + Math.sin(a) * 0.5))
      this.scene.add(mesh)
      this.fx.push({ mesh, v: new THREE.Vector3(Math.cos(a) * sp, 1 + Math.random() * 1.5, -Math.sin(a) * sp), life: 0, max: 0.5 + Math.random() * 0.3, rise: true })
    }
  }

  // A death at (x, y): what it looks like depends on what killed — a fall
  // into water, lava, spikes or the void, or a blade, fire, a bolt, the zone.
  private death(x: number, y: number, how: string) {
    const chips = (colors: string[], count: number, rise = false, spread = 3) => {
      if (!this.motion) return
      for (let i = 0; i < count; i++) {
        const mesh = box(0.24, 0.24, 0.24, new THREE.MeshBasicMaterial({ color: colors[i % colors.length], transparent: true }))
        mesh.position.set(x, rise ? 0.2 : 0.5, -y)
        const a = Math.random() * Math.PI * 2
        const sp = (0.4 + Math.random()) * spread
        const v = rise ? new THREE.Vector3(Math.cos(a) * sp * 0.25, 1.5 + Math.random() * 2, Math.sin(a) * sp * 0.25) : new THREE.Vector3(Math.cos(a) * sp, 2 + Math.random() * 3, Math.sin(a) * sp)
        this.scene.add(mesh)
        this.fx.push({ mesh, v, life: 0, max: rise ? 1.5 + Math.random() * 0.4 : 1.6 + Math.random() * 0.8, rise })
      }
    }
    // A hole's surface sits at 0.1: what lands on water or lava rides above it.
    const onHole = how === 'water' || how === 'lava' || how === 'void'
    const stain = (color: string, radius: number, seconds: number, opacity = 0.6) => {
      const mesh = new THREE.Mesh(new THREE.CircleGeometry(radius, 14), new THREE.MeshBasicMaterial({ color, transparent: true, opacity }))
      mesh.rotation.x = -Math.PI / 2
      mesh.position.set(x, onHole ? 0.125 : 0.014, -y)
      this.scene.add(mesh)
      this.fades.push({ mesh, life: 0, max: seconds, grow: 0 })
    }
    // A flash at the spot: a bright ball that swells and goes in a blink.
    const flash = (color: string) => {
      const mesh = new THREE.Mesh(new THREE.SphereGeometry(0.7, 10, 8), new THREE.MeshBasicMaterial({ color, transparent: true, opacity: 0.9 }))
      mesh.position.set(x, 0.6, -y)
      this.scene.add(mesh)
      this.fades.push({ mesh, life: 0, max: 0.35, grow: 1.4 })
    }
    const ripple = (color: string) => {
      const mesh = new THREE.Mesh(new THREE.RingGeometry(0.35, 0.65, 20), new THREE.MeshBasicMaterial({ color, transparent: true, opacity: 0.9, side: THREE.DoubleSide }))
      mesh.rotation.x = -Math.PI / 2
      mesh.position.set(x, onHole ? 0.13 : 0.03, -y)
      this.scene.add(mesh)
      this.fades.push({ mesh, life: 0, max: this.motion ? 1.2 : 0.4, grow: 3.2 })
    }
    switch (how) {
      case 'water':
        flash('#e8f8ff')
        ripple('#cfefff')
        chips(['#9fd8ff', '#e8f8ff', '#5aa8d8'], 26, true)
        stain('#e8f8ff', 0.7, 2.5, 0.5) // foam
        break
      case 'lava':
        flash('#ffd166')
        ripple('#ffb347')
        chips(['#ff8a2a', '#ffd166', '#ff5a2a'], 28, true)
        stain('#1a0c06', 0.5, 2.5)
        break
      case 'spikes':
        flash('#ff6a5a')
        chips(['#d93a2a', '#8a1f14', '#e8e8f0'], 22)
        stain('#8a1a1a', 0.8, 5, 0.85)
        break
      case 'void':
        flash('#e0d0ff')
        ripple('#b58cff')
        chips(['#b58cff', '#7a4fd1', '#e0d0ff'], 22, true, 2)
        break
      case 'fire':
        flash('#ffd166')
        chips(['#ff8c2b', '#ffd166', '#2a2220'], 28, true, 2)
        stain('#1a0c06', 0.7, 3, 0.8)
        break
      case 'bolt':
        flash('#e0d0ff')
        ripple('#c9a6ff')
        chips(['#c9a6ff', '#9b6bff', '#ffffff'], 22)
        break
      case 'zone':
        flash('#f07878')
        ripple('#f07878')
        chips(['#f07878', '#d93a2a'], 16)
        break
      default: // a blade, a spin, a boomerang: a bright flash and blood chips that stay a while
        flash('#ffffff')
        ripple('#ff6a5a')
        chips(['#d93a2a', '#8a1f14', '#ff6a5a'], 24)
        stain('#8a1a1a', 0.75, 5, 0.85)
    }
  }

  // The effects' life: chips fly, fall and settle, then fade; stains and
  // ripples fade (ripples grow); lava breathes and water glints.
  private tickFx(delta: number, now: number) {
    for (let i = this.fx.length - 1; i >= 0; i--) {
      const f = this.fx[i]
      f.life += delta
      const m = f.mesh
      if (f.rise) {
        f.v.y -= 2.5 * delta
      } else {
        f.v.y -= 9 * delta
      }
      m.position.addScaledVector(f.v, delta)
      if (!f.rise && m.position.y < 0.07) {
        m.position.y = 0.07
        f.v.set(0, 0, 0)
      }
      if (f.rise) m.rotation.y += delta * 4
      const mat = m.material as THREE.MeshBasicMaterial
      mat.opacity = Math.min(1, (f.max - f.life) / (f.max * 0.35))
      if (f.life >= f.max) {
        this.scene.remove(m)
        this.fx.splice(i, 1)
      }
    }
    for (let i = this.fades.length - 1; i >= 0; i--) {
      const f = this.fades[i]
      f.life += delta
      const k = Math.min(1, f.life / f.max)
      const mat = f.mesh.material as THREE.MeshBasicMaterial
      mat.opacity = (f.grow ? 0.9 : 0.85) * (1 - k)
      if (f.grow) f.mesh.scale.setScalar(1 + f.grow * k)
      if (k >= 1) {
        this.scene.remove(f.mesh)
        this.fades.splice(i, 1)
      }
    }
    if (!this.motion) return
    if (this.lava) this.lava.color.setHSL(0.025 + 0.012 * Math.sin(now / 500), 0.95, 0.46 + 0.05 * Math.sin(now / 350))
    for (const w of this.waters) w.offset.set((now / 12000) % 1, Math.sin(now / 1800) * 0.04)
    this.sparkles.forEach((s, i) => {
      const mat = s.material as THREE.MeshBasicMaterial
      mat.opacity = Math.max(0, Math.sin(now / 420 + i * 1.7)) * 0.8
    })
  }

  // The latest known position of a player, for aiming.
  positionOf(id: number): [number, number] | null {
    const p = this.next?.players.find((q) => q.id === id)
    return p ? [p.x, p.y] : null
  }

  // Which boomerang states the scene holds (for tests and the HUD).
  get state(): StateMsg | null {
    return this.next
  }
}

// The champion's square from Data Dragon, cut round with a coloured rim,
// as a sprite texture (nearest filtering keeps it crisp through the shader).
function roundIcon(champion: string, color: THREE.Color): THREE.Texture {
  const size = 64
  const canvas = document.createElement('canvas')
  canvas.width = size
  canvas.height = size
  const ctx = canvas.getContext('2d')!
  const texture = new THREE.CanvasTexture(canvas)
  texture.colorSpace = THREE.SRGBColorSpace
  texture.magFilter = THREE.NearestFilter
  texture.minFilter = THREE.NearestFilter
  const rim = () => {
    ctx.strokeStyle = `#${color.getHexString()}`
    ctx.lineWidth = 4
    ctx.beginPath()
    ctx.arc(size / 2, size / 2, size / 2 - 2, 0, Math.PI * 2)
    ctx.stroke()
  }
  ctx.fillStyle = `#${color.getHexString()}`
  ctx.beginPath()
  ctx.arc(size / 2, size / 2, size / 2 - 2, 0, Math.PI * 2)
  ctx.fill()
  const img = new Image()
  img.crossOrigin = 'anonymous'
  img.onload = () => {
    ctx.save()
    ctx.beginPath()
    ctx.arc(size / 2, size / 2, size / 2 - 4, 0, Math.PI * 2)
    ctx.clip()
    ctx.drawImage(img, 0, 0, size, size)
    ctx.restore()
    rim()
    texture.needsUpdate = true
  }
  img.src = championIcon(champion)
  return texture
}

// A puppet's state, exported for the HUD's kill feed names.
export type { PlayerState as ScenePlayer, BoomState as SceneBoom }
