import * as THREE from 'three'
import { buildAlley } from './alley'
import { disposeTree } from './kit'
import { PixelRenderer, type Look } from './pixel'
import { buildTavern } from './room'

// The walk (docs/tavern.md): two stages joined by the door, a camera on
// rails between fixed stops, and the tweens that drive every transition.

export type StopId = 'mouth' | 'lamps' | 'door' | 'inside' | 'bar' | 'floor' | 'machine' | 'table'

// Who can be spoken to on the walk (the cat in the alley, the regulars
// inside); each pokes a model when addressed.
export type Who = 'cat' | 'gragas' | 'kaisa' | 'velkoz' | 'samira' | 'sivir' | 'garen'

// A camera spot: where it stands and what it looks at.
export interface View {
  position: THREE.Vector3
  target: THREE.Vector3
}

export interface Stop extends View {
  id: StopId
}

export interface Stage {
  scene: THREE.Scene
  look: Look
  stops: Stop[]
  // Per-frame animation; `motion` is false under reduced motion.
  update(time: number, delta: number, motion: boolean): void
  // Someone was addressed: a nod, a hop.
  poke?(who: Who): void
  resize?(width: number, height: number): void
  dispose?(): void
}

interface Options {
  // False under reduced motion: every transition jumps to its end.
  motion: boolean
  // False while the room's walk is off (Tavern.tsx INTERIOR): the door
  // opens onto darkness, the window comes up over it, the room is never
  // shown (the user, 2026-12-07: "no desktop ainda mostra o fundo de
  // dentro, é pra tá desativado").
  interior: boolean
  // The camera arrived at a stop.
  onStop: (id: StopId) => void
  // The GPU dropped the WebGL context; the scene cannot go on.
  onLost: () => void
}

const WALK_SPEED = 2.4 // m/s
const BOB = 0.035 // m, head bob while walking
const PARALLAX = new THREE.Vector2(0.07, 0.045) // rad, pointer look-around

interface Tween {
  start: number
  duration: number
  apply: (k: number) => void
  done: () => void
}

const smooth = (k: number) => k * k * (3 - 2 * k)

export class World {
  private readonly canvas = document.createElement('canvas')
  private readonly pixel: PixelRenderer
  private readonly camera = new THREE.PerspectiveCamera(60, 1, 0.1, 90)
  private readonly alley = buildAlley()
  private readonly tavern = buildTavern()
  private stage: Stage = this.alley
  private stopIndex = 0
  private moving = false
  private tweens: Tween[] = []
  private readonly position = new THREE.Vector3()
  private readonly target = new THREE.Vector3()
  private readonly shake = new THREE.Vector3()
  private bob = 0
  private readonly pointer = new THREE.Vector2()
  private readonly look = new THREE.Vector2()
  private frame = 0
  private last = performance.now()
  private readonly observer: ResizeObserver
  private readonly options: Options

  // Throws when WebGL is unavailable; nothing is left behind then.
  constructor(host: HTMLElement, options: Options) {
    this.options = options
    this.canvas.setAttribute('aria-hidden', 'true')
    try {
      this.pixel = new PixelRenderer(this.canvas)
    } catch (error) {
      for (const stage of [this.alley, this.tavern]) {
        stage.dispose?.()
        disposeTree(stage.scene)
      }
      throw error
    }
    host.append(this.canvas)
    this.canvas.addEventListener('webglcontextlost', this.onContextLost)
    this.observer = new ResizeObserver(() => this.pixel.resize())
    this.observer.observe(host)
    this.pixel.observeSize((width, height) => {
      this.camera.aspect = width / height
      this.camera.updateProjectionMatrix()
      this.alley.resize?.(width, height)
      this.tavern.resize?.(width, height)
    })
    this.pixel.resize()
    if (options.motion) window.addEventListener('pointermove', this.onPointer)
    this.enterStage(this.alley, 0)
    // Build the tavern's shaders now, so the door does not hitch.
    this.pixel.compile(this.tavern.scene, this.camera)
    this.frame = requestAnimationFrame(this.tick)
  }

  // dark: through the door with the room off; the stop reads as "inside".
  private dark = false

  get stop(): StopId {
    return this.dark ? 'inside' : this.stage.stops[this.stopIndex].id
  }

  // Steps to the next (1) or previous (-1) stop; false when there is none
  // or the camera is already moving.
  walk(step: 1 | -1): boolean {
    if (this.dark && step === -1 && !this.moving) {
      // Back out of the dark: the alley's door again.
      this.dark = false
      this.moving = true
      void this.tween(0.5, (k) => (this.pixel.fade = 1 - k)).then(() => {
        this.pixel.fade = 0
        this.moving = false
        this.options.onStop(this.stop)
      })
      return true
    }
    const next = this.stopIndex + step
    if (this.moving || next < 0 || next >= this.stage.stops.length) return false
    this.stopIndex = next
    const stop = this.stage.stops[next]
    void this.travel(stop).then(() => this.options.onStop(stop.id))
    return true
  }

  // Straight to a stop of the current stage (the floor's "sit with
  // Garen" walks to the table); false while moving or if it is not here.
  walkTo(id: StopId): boolean {
    const index = this.stage.stops.findIndex((s) => s.id === id)
    if (this.moving || index < 0 || index === this.stopIndex) return false
    this.stopIndex = index
    const stop = this.stage.stops[index]
    void this.travel(stop).then(() => this.options.onStop(stop.id))
    return true
  }

  // Step up to the door, knock three times, and the slot opens.
  async knock() {
    await this.travel(this.alley.door.peek)
    for (let i = 0; i < 3; i++) {
      await this.tween(0.16, (k) => this.shake.set(0, 0, -Math.sin(k * Math.PI) * 0.03))
      this.alley.door.knock()
      await this.tween(0.1, () => {})
    }
    await this.tween(0.35, (k) => this.alley.door.slot(k))
  }

  // The slot shuts and you step back from the door.
  async leaveDoor() {
    await this.tween(0.3, (k) => this.alley.door.slot(1 - k))
    await this.travel(this.stage.stops[this.stopIndex])
  }

  // The slot shuts, the door swings, the camera walks through, and the
  // alley dissolves into the tavern.
  async enter() {
    this.moving = true
    await this.tween(0.3, (k) => this.alley.door.slot(1 - k))
    await this.tween(1.1, (k) => this.alley.door.open(k))
    const { through } = this.alley.door
    const from = this.position.clone()
    const fromTarget = this.target.clone()
    await this.tween(1.2, (k) => {
      this.position.lerpVectors(from, through.position, k)
      this.target.lerpVectors(fromTarget, through.target, k)
      this.pixel.fade = Math.max(0, k * 2 - 1)
    })
    if (!this.options.interior) {
      // The room stays dark; the window opens over the black.
      this.dark = true
      this.moving = false
      this.options.onStop(this.stop)
      return
    }
    this.enterStage(this.tavern, 0)
    await this.tween(0.7, (k) => (this.pixel.fade = 1 - k))
    this.pixel.fade = 0
    this.moving = false
    this.options.onStop(this.stop)
  }

  // Addressing someone: the stage animates them.
  talk(who: Who) {
    this.stage.poke?.(who)
  }

  // Sivir robs you at the door: she steps up to the camera, stays a
  // moment, and slips back into the shadows (the caption says how much).
  async robbery() {
    this.moving = true
    if (!this.options.interior) {
      await this.tween(2.4, () => {}) // in the dark: the caption alone tells it
      this.moving = false
      return
    }
    await this.tween(0.9, (k) => this.tavern.sivirAt(smooth(k)))
    await this.tween(1.8, () => {})
    await this.tween(0.8, (k) => this.tavern.sivirAt(1 - smooth(k)))
    this.moving = false
  }

  // Skip mode: straight to the last stop of the tavern.
  showTable() {
    if (!this.options.interior) {
      this.enterStage(this.alley, this.alley.stops.length - 1)
      this.dark = true
      this.pixel.fade = 1
      this.options.onStop(this.stop)
      return
    }
    this.enterStage(this.tavern, this.tavern.stops.length - 1)
    this.options.onStop(this.stop)
  }

  dispose() {
    cancelAnimationFrame(this.frame)
    window.removeEventListener('pointermove', this.onPointer)
    this.canvas.removeEventListener('webglcontextlost', this.onContextLost)
    this.observer.disconnect()
    for (const stage of [this.alley, this.tavern]) {
      stage.dispose?.()
      disposeTree(stage.scene)
    }
    this.pixel.dispose()
    this.canvas.remove()
  }

  private enterStage(stage: Stage, index: number) {
    this.stage = stage
    this.stopIndex = index
    this.pixel.setLook(stage.look)
    this.position.copy(stage.stops[index].position)
    this.target.copy(stage.stops[index].target)
  }

  private async travel(view: View) {
    this.moving = true
    const from = this.position.clone()
    const fromTarget = this.target.clone()
    const distance = from.distanceTo(view.position)
    const steps = Math.max(1, Math.round(distance / 0.8))
    await this.tween(Math.max(0.7, distance / WALK_SPEED), (k) => {
      const e = smooth(k)
      this.position.lerpVectors(from, view.position, e)
      this.target.lerpVectors(fromTarget, view.target, e)
      this.bob = Math.abs(Math.sin(e * steps * Math.PI)) * BOB
    })
    this.bob = 0
    this.moving = false
  }

  // Under reduced motion every tween jumps to its end.
  private tween(duration: number, apply: (k: number) => void): Promise<void> {
    if (!this.options.motion) {
      apply(1)
      return Promise.resolve()
    }
    return new Promise((done) => this.tweens.push({ start: performance.now(), duration: duration * 1000, apply, done }))
  }

  private readonly onPointer = (event: PointerEvent) => {
    this.pointer.set((event.clientX / window.innerWidth) * 2 - 1, (event.clientY / window.innerHeight) * 2 - 1)
  }

  private readonly onContextLost = () => {
    cancelAnimationFrame(this.frame)
    this.options.onLost()
  }

  private readonly tick = (now: number) => {
    this.frame = requestAnimationFrame(this.tick)
    const delta = Math.min(0.1, (now - this.last) / 1000)
    this.last = now

    this.tweens = this.tweens.filter((t) => {
      const k = Math.min(1, (now - t.start) / t.duration)
      t.apply(k)
      if (k < 1) return true
      t.done()
      return false
    })

    this.stage.update(now / 1000, delta, this.options.motion)

    this.camera.position.copy(this.position).add(this.shake)
    this.camera.position.y += this.bob
    this.camera.lookAt(this.target)
    if (this.options.motion) {
      this.look.lerp(this.pointer, Math.min(1, delta * 4))
      this.camera.rotateY(-this.look.x * PARALLAX.x)
      this.camera.rotateX(-this.look.y * PARALLAX.y)
    }
    this.pixel.render(this.stage.scene, this.camera)
  }
}
