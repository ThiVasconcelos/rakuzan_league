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
const FALLEN = new THREE.Color('#6b6b6b')

const TICK = 1 / 30

interface Puppet {
  group: THREE.Group
  icon: THREE.Sprite
  ring: THREE.Mesh
  shadow: THREE.Mesh
  slash: THREE.Mesh
  held: THREE.Mesh // the boomerang in hand, shown only while holding
  color: THREE.Color
}

interface Boom {
  mesh: THREE.Mesh
  color: THREE.Color
}

export class ArenaScene {
  private readonly canvas = document.createElement('canvas')
  private readonly pixel: PixelRenderer
  private readonly scene = new THREE.Scene()
  private readonly camera = new THREE.PerspectiveCamera(22, 1, 0.1, 90)
  private readonly puppets = new Map<number, Puppet>()
  private readonly booms = new Map<number, Boom>()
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

  private build(start: StartMsg) {
    const { width, height, pillars } = start
    this.scene.background = new THREE.Color('#0b0e0a')
    this.scene.add(new THREE.HemisphereLight('#9fc2ff', '#2a3a1a', 0.9))
    const sun = new THREE.DirectionalLight('#ffe6b0', 1.6)
    sun.position.set(6, 14, 8)
    this.scene.add(sun)

    // The floor: Rift grass with a lighter lane cross, pixel texels.
    const grass = new THREE.MeshLambertMaterial({
      map: canvasTexture(
        64,
        (ctx, rand) => {
          ctx.fillStyle = '#33432a'
          ctx.fillRect(0, 0, 64, 64)
          for (let i = 0; i < 900; i++) {
            ctx.fillStyle = rand() < 0.5 ? '#43583a' : '#273321'
            ctx.fillRect(Math.floor(rand() * 64), Math.floor(rand() * 64), 1, 1)
          }
        },
        4,
      ),
    })
    this.scene.add(place(box(width, 0.2, height, grass), 0, -0.1, 0))
    const lane = new THREE.MeshLambertMaterial({ color: '#5b4c30' })
    this.scene.add(place(box(width, 0.02, 1.2, lane), 0, 0.011, 0))
    this.scene.add(place(box(1.2, 0.02, height, lane), 0, 0.011, 0))

    // Walls: low stone, so the camera sees over them.
    const stone = new THREE.MeshLambertMaterial({ color: '#7a7074' })
    const wallH = 0.7
    this.scene.add(place(box(width + 0.6, wallH, 0.3, stone), 0, wallH / 2, -height / 2 - 0.15))
    this.scene.add(place(box(width + 0.6, wallH, 0.3, stone), 0, wallH / 2, height / 2 + 0.15))
    this.scene.add(place(box(0.3, wallH, height + 0.6, stone), -width / 2 - 0.15, wallH / 2, 0))
    this.scene.add(place(box(0.3, wallH, height + 0.6, stone), width / 2 + 0.15, wallH / 2, 0))

    // Pillars: Rift-blue crystal blocks with a glowing cap.
    const crystal = new THREE.MeshLambertMaterial({ color: '#3f5a9c' })
    for (const p of pillars) {
      this.scene.add(place(box(p.W, 1.4, p.H, crystal), p.X, 0.7, -p.Y))
      this.scene.add(place(box(p.W * 0.6, 0.1, p.H * 0.6, glow('#5b7fd1', 1.3)), p.X, 1.45, -p.Y))
    }

    for (const seat of start.players) this.puppets.set(seat.id, this.makePuppet(seat))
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

  // A player: the icon as a round billboard, a ring in their colour on
  // the floor, a shadow, and the slash arc.
  private makePuppet(seat: Seat): Puppet {
    const color = new THREE.Color(champColor(seat.champion))
    const group = new THREE.Group()
    const icon = new THREE.Sprite(new THREE.SpriteMaterial({ map: roundIcon(seat.champion, color), transparent: true }))
    icon.scale.setScalar(1.0) // the hitbox's width (PlayerRadius 0.5)
    icon.position.y = 0.9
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
    group.add(icon, ring, shadow, slash, held)
    this.scene.add(group)
    return { group, icon, ring, shadow, slash, held, color }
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
    for (const p of next.players) {
      const puppet = this.puppets.get(p.id)
      if (!puppet) continue
      const from = byId.get(p.id) ?? p
      const x = from.x + (p.x - from.x) * k
      const y = from.y + (p.y - from.y) * k
      puppet.group.position.set(x, 0, -y)
      puppet.group.visible = p.alive
      puppet.icon.material.opacity = p.dashing ? 0.45 : 1
      // Charging a throw: the ring swells and the boomerang in hand rises
      // and spins faster.
      const charge = p.charge ?? 0
      puppet.ring.scale.setScalar((p.holding ? 1 : 0.8) * (1 + charge * 0.5))
      ;(puppet.ring.material as THREE.MeshBasicMaterial).opacity = p.holding ? 1 : 0.45
      puppet.held.visible = p.holding
      puppet.held.position.set(Math.cos(p.dir) * 0.55, 0.55 + charge * 0.35, -Math.sin(p.dir) * 0.55)
      if (this.motion) puppet.held.rotation.y = (now / 400) * (1 + charge * 6)
      puppet.slash.visible = p.slash
      puppet.slash.rotation.z = p.dir - Math.PI * 0.45
      if (this.motion && p.alive) puppet.icon.position.y = 0.9 + Math.sin(now / 180 + p.id) * 0.03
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
