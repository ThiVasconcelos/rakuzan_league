import * as THREE from 'three'
import { GLTFLoader } from 'three/examples/jsm/loaders/GLTFLoader.js'
import { box, brickTexture, bulb, disposeTree, glow, haloTexture, neonKraken, place, plankTexture, random } from './kit'
import type { Look } from './pixel'
import type { Stage, Stop, Who } from './world'

// Scene 2: the Kraken's tavern — a warm brick speakeasy. Gragas runs the
// bar, Kai'Sa drinks at it, Vel'Koz floats in a corner, Sivir lurks under
// the neon, Samira warms up by the fire and Garen waits at his table
// (docs/tavern.md). The regulars are the game models, in bind pose, made by
// tools/tavern/skn2glb.mjs.

const LOOK: Look = {
  palette: [
    // warm darks
    '#0b0605', '#160c09', '#22120d', '#2f1911', '#3e2116',
    // brick and rust
    '#552a1a', '#6e341e', '#8a4123', '#a85029', '#c66532', '#e08442',
    // wood
    '#3a2416', '#523420', '#6d4529', '#8a5a34',
    // lamp gold
    '#b5793a', '#d99a48', '#f0be5e', '#ffdc8a', '#fff2c8',
    // deep reds
    '#4a1216', '#7a1c1f', '#a82a28', '#d2443a',
    // steel and blue
    '#1a1d30', '#283055', '#3a4d8a', '#5b77bf', '#93b0e6', '#cdd9f2',
    // violet and magenta
    '#2f1a3f', '#55307a', '#8752b5', '#c08ae8', '#e05aa6',
    // teal neon
    '#0f3a3a', '#1f6e66', '#3cc2ae', '#9af2e2',
    // bottle greens
    '#1c3324', '#2f5a3a', '#5a9156',
    // skin
    '#9c6a4e', '#c9936e', '#ebc19c',
    // grays
    '#4a4246', '#7a7074', '#b4aaa8', '#e8e2dc',
  ],
  ink: '#0b0605',
  exposure: 1.25,
  vignette: 0.5,
}

const HALF = 6 // the room spans ±HALF on x and z
const HEIGHT = 4.2
const BAR_X = -3.7
const GAREN_TABLE = new THREE.Vector3(2.0, 0, -3.9)
const FIRE = new THREE.Vector3(4.5, 0, -HALF)

// The slot machine's cabinet, against the right wall by the fireplace.
const MACHINE = new THREE.Vector3(HALF - 0.45, 0, -1.6)

const STOPS: Stop[] = [
  { id: 'inside', position: new THREE.Vector3(0.2, 1.65, 5.0), target: new THREE.Vector3(0, 1.6, -3) },
  { id: 'bar', position: new THREE.Vector3(-1.0, 1.6, 2.9), target: new THREE.Vector3(-4.4, 1.45, -0.6) },
  { id: 'floor', position: new THREE.Vector3(0.6, 1.6, 2.0), target: new THREE.Vector3(0.8, 1.7, -5) },
  { id: 'machine', position: new THREE.Vector3(3.6, 1.55, -0.4), target: new THREE.Vector3(MACHINE.x, 1.3, MACHINE.z) },
  // Garen on the left third, leaving room for the system window.
  { id: 'table', position: new THREE.Vector3(1.3, 1.5, -1.5), target: new THREE.Vector3(3.2, 1.45, -4.8) },
]

// Where Sivir stands when she robs you at the door: in front of the
// first stop, facing it.
const ROBBERY = new THREE.Vector3(-0.3, 0, 3.2)

export interface TavernStage extends Stage {
  // Sivir between her corner (0) and the door (1).
  sivirAt(k: number): void
}

interface Regular {
  model: string
  position: THREE.Vector3
  // Toward this point; level, so nobody tilts.
  faces: THREE.Vector3
  scale: number
}

// Champion scales bring everyone near 1.8 m beside human-sized furniture.
const REGULARS: Regular[] = [
  { model: 'garen', position: new THREE.Vector3(2.0, 0, -4.75), faces: STOPS[4].position, scale: 0.8 },
  { model: 'gragas', position: new THREE.Vector3(-4.75, 0, -0.7), faces: new THREE.Vector3(0, 0, 1.5), scale: 0.95 },
  { model: 'kaisa', position: new THREE.Vector3(-2.95, 0, -2.5), faces: STOPS[1].position, scale: 0.8 },
  { model: 'sivir', position: new THREE.Vector3(-0.5, 0, -5.35), faces: new THREE.Vector3(0.5, 0, 2), scale: 0.88 },
  { model: 'samira', position: new THREE.Vector3(4.6, 0, -4.2), faces: new THREE.Vector3(0, 0, 0), scale: 0.8 },
]
// How much of a champion's texture shows without light.
const SELF_ILLUMINATION = 0.22
// The loan shark floats in the back-left corner.
const VELKOZ = new THREE.Vector3(-3.0, 2.15, -4.7)

const lambert = (color: string) => new THREE.MeshLambertMaterial({ color })

function chair(wood: THREE.Material) {
  const g = new THREE.Group()
  g.add(place(box(0.42, 0.05, 0.42, wood), 0, 0.46, 0))
  g.add(place(box(0.42, 0.5, 0.05, wood), 0, 0.72, -0.19))
  for (const [x, z] of [[-0.18, -0.18], [0.18, -0.18], [-0.18, 0.18], [0.18, 0.18]]) g.add(place(box(0.04, 0.46, 0.04, wood), x, 0.23, z))
  return g
}

export function buildTavern(): TavernStage {
  const scene = new THREE.Scene()
  scene.background = new THREE.Color('#0b0605')
  scene.fog = new THREE.FogExp2('#1c0e08', 0.045)
  const rand = random(3)
  const halo = haloTexture()

  const bricks = new THREE.MeshLambertMaterial({
    map: brickTexture(['#7a3324', '#84391f', '#6e2e20', '#8a4026'], '#2a160e', 4),
  })
  const floorWood = new THREE.MeshLambertMaterial({ map: plankTexture(['#4a2e1c', '#553522', '#3f2718', '#5c3b24'], '#1d110a', 5) })
  const darkWood = new THREE.MeshLambertMaterial({ map: plankTexture(['#2e1c12', '#352015', '#281810'], '#120a06', 6) })
  const counterWood = new THREE.MeshLambertMaterial({ map: plankTexture(['#5a3320', '#64391f', '#4e2c1a'], '#22120a', 7) })
  const polished = new THREE.MeshStandardMaterial({ color: '#3a1e12', roughness: 0.25, metalness: 0.1 })
  const brass = new THREE.MeshStandardMaterial({ color: '#c08a3a', roughness: 0.3, metalness: 0.8, side: THREE.DoubleSide })
  const iron = new THREE.MeshStandardMaterial({ color: '#2a2422', roughness: 0.6, metalness: 0.5 })

  // Shell: floor, brick walls, a plank ceiling with beams.
  scene.add(place(box(HALF * 2, 0.1, HALF * 2, floorWood), 0, -0.05, 0))
  scene.add(place(box(HALF * 2, 0.1, HALF * 2, darkWood), 0, HEIGHT + 0.05, 0))
  for (const [x, z, w, d] of [[-HALF - 0.2, 0, 0.4, HALF * 2], [HALF + 0.2, 0, 0.4, HALF * 2], [0, -HALF - 0.2, HALF * 2 + 0.8, 0.4], [0, HALF + 0.2, HALF * 2 + 0.8, 0.4]]) {
    scene.add(place(box(w, HEIGHT, d, bricks), x, HEIGHT / 2, z))
  }
  for (const z of [-4.5, -1.5, 1.5, 4.5]) scene.add(place(box(HALF * 2, 0.26, 0.3, darkWood), 0, HEIGHT - 0.13, z))
  scene.add(place(box(HALF * 2, 0.3, 0.12, darkWood), 0, 0.15, -HALF + 0.06)) // skirting

  scene.add(new THREE.HemisphereLight('#6a3420', '#120806', 0.45))

  // The bar along the left wall.
  scene.add(place(box(0.6, 1.1, 6.6, counterWood), BAR_X, 0.55, -0.8))
  scene.add(place(box(0.85, 0.08, 6.8, polished), BAR_X + 0.05, 1.14, -0.8))
  const rail = new THREE.Mesh(new THREE.CylinderGeometry(0.03, 0.03, 6.6, 6), brass)
  rail.rotation.x = Math.PI / 2
  scene.add(place(rail, BAR_X + 0.42, 0.22, -0.8))
  scene.add(place(box(0.55, 1.0, 6.4, darkWood), -HALF + 0.3, 0.5, -0.8)) // back counter
  for (const z of [-2.6, -2.3, -2.0]) {
    scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.025, 0.025, 0.3, 6), brass), BAR_X - 0.1, 1.33, z)) // taps
  }
  const mug = new THREE.MeshStandardMaterial({ color: '#d9b070', roughness: 0.4, metalness: 0.2 })
  for (const [z, x] of [[-1.4, BAR_X + 0.2], [0.8, BAR_X + 0.15], [2.0, BAR_X + 0.25]]) {
    scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.06, 0.06, 0.16, 8), mug), x, 1.26, z))
  }

  // Shelves of bottles, backlit.
  const glass = ['#2f6b3d', '#8a5a1a', '#7a1c1f', '#3a4d8a', '#55307a', '#a8a070'].map(
    (color) => new THREE.MeshStandardMaterial({ color, roughness: 0.15, metalness: 0.1, emissive: color, emissiveIntensity: 0.3 }),
  )
  const bottleBody = new THREE.CylinderGeometry(0.05, 0.05, 0.22, 6)
  const bottleNeck = new THREE.CylinderGeometry(0.018, 0.022, 0.1, 5)
  const backlight = glow('#ffb35a', 1.6)
  for (const y of [1.5, 2.1, 2.7]) {
    scene.add(place(box(0.35, 0.05, 6.2, darkWood), -HALF + 0.18, y, -0.8))
    scene.add(place(box(0.02, 0.04, 6.0, backlight), -HALF + 0.02, y + 0.06, -0.8))
    for (let z = -3.7; z < 2.2; z += 0.14 + rand() * 0.12) {
      const material = glass[Math.floor(rand() * glass.length)]
      const scale = 0.8 + rand() * 0.5
      const bottle = place(new THREE.Mesh(bottleBody, material), -HALF + 0.2, y + 0.025 + 0.11 * scale, z)
      bottle.scale.y = scale
      scene.add(bottle, place(new THREE.Mesh(bottleNeck, material), -HALF + 0.2, y + 0.025 + 0.22 * scale + 0.05, z))
    }
  }
  const barGlow = new THREE.PointLight('#ff9a40', 7, 5, 2)
  barGlow.position.set(-HALF + 0.8, 2.2, -0.8)
  scene.add(barGlow)

  // Stools along the bar.
  for (const z of [-3.2, -2.0, -0.8, 0.4, 1.6]) {
    scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.2, 0.2, 0.06, 10), polished), BAR_X + 0.75, 0.75, z))
    scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.035, 0.035, 0.75, 6), brass), BAR_X + 0.75, 0.37, z))
    scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.18, 0.2, 0.04, 10), iron), BAR_X + 0.75, 0.02, z))
  }

  // Tables, chairs and candles.
  const tables: Array<[x: number, z: number, r: number]> = [
    [1.4, 0.8, 0.55],
    [-0.8, -2.6, 0.5],
    [GAREN_TABLE.x, GAREN_TABLE.z, 0.75],
  ]
  for (const [x, z, r] of tables) {
    scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(r, r, 0.06, 14), counterWood), x, 0.8, z))
    scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.06, 0.08, 0.78, 6), darkWood), x, 0.39, z))
    scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.3, 0.32, 0.04, 10), iron), x, 0.02, z))
    scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.03, 0.03, 0.12, 6), lambert('#e8dcc0')), x + 0.1, 0.89, z + 0.1))
    scene.add(place(new THREE.Mesh(new THREE.ConeGeometry(0.02, 0.05, 4), glow('#ffb35a', 5)), x + 0.1, 0.98, z + 0.1))
  }
  for (const [x, z, a] of [[1.4, 1.5, Math.PI], [2.1, 0.6, -Math.PI / 2], [-0.8, -1.9, Math.PI], [-1.5, -2.7, Math.PI / 2], [GAREN_TABLE.x - 1.0, GAREN_TABLE.z + 0.3, Math.PI / 2]]) {
    scene.add(place(chair(darkWood), x, 0, z, a))
  }
  scene.add(place(box(2.6, 0.02, 2.2, lambert('#5a1a1c')), GAREN_TABLE.x, 0.01, GAREN_TABLE.z - 0.3)) // rug
  const candle = new THREE.PointLight('#ffb35a', 2.5, 3, 2)
  candle.position.set(GAREN_TABLE.x + 0.1, 1.05, GAREN_TABLE.z + 0.1)
  scene.add(candle)
  // Cards and a coin stack on Garen's table.
  for (let i = 0; i < 5; i++) scene.add(place(box(0.09, 0.005, 0.13, lambert('#e8e2dc')), GAREN_TABLE.x - 0.3 + i * 0.05, 0.835 + i * 0.002, GAREN_TABLE.z + 0.2, i * 0.3))
  for (let i = 0; i < 6; i++) scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.035, 0.035, 0.012, 8), brass), GAREN_TABLE.x + 0.3, 0.84 + i * 0.013, GAREN_TABLE.z))

  // Hanging lamps.
  const lamps: Array<[x: number, z: number, drop: number]> = [
    [-3.5, -2.5, 1.2],
    [-4.3, 0.6, 1.1],
    [1.4, 0.8, 1.3],
    [-0.8, -2.6, 1.3],
    [GAREN_TABLE.x, GAREN_TABLE.z, 1.35],
  ]
  const shadeGeometry = new THREE.ConeGeometry(0.28, 0.24, 12, 1, true)
  const lampLights = lamps.map(([x, z, drop]) => {
    const y = HEIGHT - drop
    scene.add(place(box(0.015, drop, 0.015, iron), x, HEIGHT - drop / 2, z))
    scene.add(place(new THREE.Mesh(shadeGeometry, brass), x, y, z))
    scene.add(place(new THREE.Mesh(new THREE.SphereGeometry(0.07, 8, 6), glow('#ffd08a', 6)), x, y - 0.1, z))
    const lamp = bulb(halo, '#ffaa55', 14, 6, 1.2)
    scene.add(place(lamp.group, x, y - 0.18, z))
    return lamp
  })

  // Fireplace in the back wall, right of Garen.
  const stone = lambert('#3a3234')
  scene.add(place(box(0.3, 1.4, 0.5, stone), FIRE.x - 0.85, 0.7, FIRE.z + 0.25))
  scene.add(place(box(0.3, 1.4, 0.5, stone), FIRE.x + 0.85, 0.7, FIRE.z + 0.25))
  scene.add(place(box(2.0, 0.35, 0.6, stone), FIRE.x, 1.55, FIRE.z + 0.3))
  scene.add(place(box(1.4, 1.1, 0.4, lambert('#0b0605')), FIRE.x, 0.6, FIRE.z + 0.05))
  for (const dx of [-0.25, 0.2]) {
    const log = new THREE.Mesh(new THREE.CylinderGeometry(0.07, 0.07, 0.8, 6), lambert('#3a2416'))
    log.rotation.set(0, 0.3, Math.PI / 2)
    scene.add(place(log, FIRE.x + dx * 0.3, 0.1, FIRE.z + 0.4 + dx))
  }
  const flames = ['#ff6a1f', '#ffaa33', '#ffd76a'].map((color, i) => {
    const flame = new THREE.Mesh(new THREE.ConeGeometry(0.16 - i * 0.04, 0.5 - i * 0.1, 5), glow(color, 3 + i))
    scene.add(place(flame, FIRE.x + (i - 1) * 0.15, 0.35, FIRE.z + 0.4))
    return flame
  })
  const fire = new THREE.PointLight('#ff6a1f', 16, 8, 2)
  fire.position.set(FIRE.x, 0.7, FIRE.z + 0.9)
  scene.add(fire)

  // Bilgewater on the walls: a ship's wheel over Garen, the Kraken's neon
  // over the back, posters with no words, barrels by the door.
  const wheel = new THREE.Group()
  wheel.add(new THREE.Mesh(new THREE.TorusGeometry(0.45, 0.04, 6, 20), darkWood))
  for (let i = 0; i < 8; i++) {
    const spoke = box(0.04, 1.2, 0.04, darkWood)
    spoke.rotation.z = (i * Math.PI) / 8
    wheel.add(spoke)
  }
  wheel.add(new THREE.Mesh(new THREE.CylinderGeometry(0.09, 0.09, 0.08, 8).rotateX(Math.PI / 2), brass))
  scene.add(place(wheel, GAREN_TABLE.x, 2.95, -HALF + 0.08))

  const sign = neonKraken(halo, '#3cc2ae')
  const signLight = new THREE.PointLight('#3cc2ae', 5, 5, 2)
  signLight.position.set(0, 0.5, 0.7)
  sign.group.add(signLight)
  scene.add(place(sign.group, -1.0, 2.2, -HALF + 0.05))

  const paper = lambert('#d9c49a')
  for (const [z, y] of [[-3.4, 2.1], [-2.6, 2.3], [-1.2, 1.9]]) {
    scene.add(place(box(0.02, 0.68, 0.5, paper), HALF - 0.02, y, z))
    scene.add(place(box(0.01, 0.3, 0.3, lambert('#3a2416')), HALF - 0.035, y + 0.06, z))
  }
  for (const [x, z] of [[-3.0, 3.6], [-3.0, 4.4], [-3.0, 4.0]]) {
    const barrel = new THREE.Mesh(new THREE.CylinderGeometry(0.33, 0.33, 0.9, 10), counterWood)
    scene.add(place(barrel, x, z === 4.0 ? 1.25 : 0.45, z))
    if (z === 4.0) barrel.rotation.x = Math.PI / 2
  }

  // The slot machine: a cabinet with three little reels, a gold trim and
  // pink and cyan bulbs chasing around its face (the Rengarzinho).
  const cabinet = new THREE.Group()
  cabinet.add(place(box(0.9, 1.9, 0.5, lambert('#2f1a3f')), 0, 0.95, 0))
  cabinet.add(place(box(0.95, 0.06, 0.55, brass), 0, 1.93, 0))
  cabinet.add(place(box(0.8, 0.5, 0.04, lambert('#0b0605')), 0, 1.25, 0.26))
  for (const dx of [-0.24, 0, 0.24]) {
    cabinet.add(place(box(0.2, 0.3, 0.02, lambert('#e8e2dc')), dx, 1.25, 0.29))
    cabinet.add(place(box(0.14, 0.14, 0.01, lambert('#8a4123')), dx, 1.25, 0.3))
  }
  cabinet.add(place(box(0.7, 0.18, 0.03, glow('#e05aa6', 2.5)), 0, 1.68, 0.26)) // the marquee
  cabinet.add(place(box(0.5, 0.12, 0.06, brass), 0, 0.85, 0.27)) // the coin tray
  const lever = new THREE.Mesh(new THREE.CylinderGeometry(0.02, 0.02, 0.5, 6), iron)
  cabinet.add(place(lever, 0.52, 1.35, 0.1))
  cabinet.add(place(new THREE.Mesh(new THREE.SphereGeometry(0.06, 8, 6), glow('#d2443a', 2)), 0.52, 1.6, 0.1))
  const bulbs = Array.from({ length: 10 }, (_, i) => {
    const pink = i % 2 === 0
    const b = place(new THREE.Mesh(new THREE.SphereGeometry(0.025, 6, 4), glow(pink ? '#e05aa6' : '#3cc2ae', 3)), -0.4 + (i % 5) * 0.2, i < 5 ? 1.85 : 1.0, 0.27)
    cabinet.add(b)
    return b
  })
  const machineLight = new THREE.PointLight('#e05aa6', 5, 4, 2)
  cabinet.add(place(machineLight, 0, 1.4, 0.8))
  scene.add(place(cabinet, MACHINE.x, 0, MACHINE.z, -Math.PI / 2))

  // Vel'Koz's own glow, so the corner reads.
  const voidLight = new THREE.PointLight('#b25cff', 7, 5, 2)
  scene.add(place(voidLight, VELKOZ.x + 0.7, VELKOZ.y - 0.3, VELKOZ.z + 0.9))

  // The regulars, loaded once the room is up.
  const loanShark = new THREE.Group()
  scene.add(place(loanShark, VELKOZ.x, VELKOZ.y, VELKOZ.z, Math.atan2(-VELKOZ.x, -VELKOZ.z)))
  const breathing: THREE.Object3D[] = []
  const models = new Map<string, THREE.Object3D>()
  // A poke: when it started (seconds), per model; the hop lasts POKE s.
  const pokes = new Map<string, number>()
  const POKE = 0.7
  let clock = 0
  let disposed = false
  const loader = new GLTFLoader()
  const load = (model: string, add: (model: THREE.Object3D) => void) =>
    loader.load(`${import.meta.env.BASE_URL}tavern/models/${model}.glb`, (gltf) => {
      if (disposed) {
        disposeTree(gltf.scene)
        return
      }
      // League skins glow a little on their own (their selfIllumination),
      // which keeps champions readable in dark corners.
      gltf.scene.traverse((object) => {
        if (object instanceof THREE.Mesh && object.material instanceof THREE.MeshStandardMaterial) {
          object.material.emissive.set('#ffffff')
          object.material.emissiveMap = object.material.map
          object.material.emissiveIntensity = SELF_ILLUMINATION
        }
      })
      add(gltf.scene)
    })
  for (const regular of REGULARS) {
    load(regular.model, (model) => {
      model.scale.setScalar(regular.scale)
      const { position, faces } = regular
      scene.add(place(model, position.x, position.y, position.z, Math.atan2(faces.x - position.x, faces.z - position.z)))
      breathing.push(model)
      models.set(regular.model, model)
    })
  }
  load('velkoz', (model) => {
    model.scale.setScalar(0.5)
    // Its feet are the tentacle tips: hang it from the eye instead.
    model.position.y = -0.5 * 3.25 * 0.75
    loanShark.add(model)
    models.set('velkoz', loanShark)
  })
  const sivirHome = REGULARS.find((r) => r.model === 'sivir')!
  const sivirHomeYaw = Math.atan2(sivirHome.faces.x - sivirHome.position.x, sivirHome.faces.z - sivirHome.position.z)
  const robberyYaw = Math.atan2(STOPS[0].position.x - ROBBERY.x, STOPS[0].position.z - ROBBERY.z)

  return {
    scene,
    look: LOOK,
    stops: STOPS,
    poke(who: Who) {
      pokes.set(who, clock)
    },
    sivirAt(k) {
      const sivir = models.get('sivir')
      if (!sivir) return
      sivir.position.lerpVectors(sivirHome.position, ROBBERY, k)
      sivir.rotation.y = sivirHomeYaw + (robberyYaw - sivirHomeYaw) * k
    },
    update(time, _delta, motion) {
      clock = time
      if (!motion) return
      loanShark.position.y = VELKOZ.y + Math.sin(time * 1.4) * 0.12
      loanShark.rotation.z = Math.sin(time * 0.9) * 0.05
      voidLight.position.y = VELKOZ.y - 0.3 + Math.sin(time * 1.4) * 0.12
      // Alive without a rig: everyone breathes, sways a little from foot
      // to foot, and hops with a nod when addressed.
      breathing.forEach((model, i) => {
        model.scale.y = model.scale.x * (1 + Math.sin(time * 1.6 + i * 1.3) * 0.008)
        model.rotation.z = Math.sin(time * 0.6 + i * 2.1) * 0.012
      })
      for (const [who, start] of pokes) {
        const model = models.get(who)
        const k = (time - start) / POKE
        if (!model) continue
        if (k >= 1) {
          model.position.y = who === 'velkoz' ? model.position.y : 0
          model.rotation.x = 0
          pokes.delete(who)
          continue
        }
        const hop = Math.sin(k * Math.PI)
        if (who !== 'velkoz') model.position.y = hop * 0.12
        model.rotation.x = Math.sin(k * Math.PI * 2) * 0.08 // the nod
      }
      bulbs.forEach((b, i) => (b.visible = Math.floor(time * 6 + i) % 3 !== 0))
      machineLight.intensity = 4 + Math.sin(time * 6) * 1.5

      const flicker = Math.sin(time * 13) * 0.5 + Math.sin(time * 7.3) * 0.5
      fire.intensity = 16 + flicker * 4
      flames.forEach((f, i) => (f.scale.y = 1 + Math.sin(time * (9 + i * 3) + i) * 0.2))
      candle.intensity = 2.5 + Math.sin(time * 11) * 0.4
      lampLights.forEach((l, i) => (l.light.intensity = 14 + Math.sin(time * 0.7 + i) * 0.6))
      const stutter = Math.sin(time * 19) > 0.985 && Math.sin(time * 0.5) > 0.2
      sign.neon.color.copy(sign.base).multiplyScalar(stutter ? 0.3 : 1)
      signLight.intensity = stutter ? 1.5 : 5
    },
    dispose() {
      disposed = true
    },
  }
}
