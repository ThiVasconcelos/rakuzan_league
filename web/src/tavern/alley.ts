import * as THREE from 'three'
import { Reflector } from 'three/examples/jsm/objects/Reflector.js'
import { box, brickTexture, bulb, canvasTexture, cobbleTexture, glow, haloSprite, haloTexture, neonKraken, place, plankTexture, random } from './kit'
import type { Look } from './pixel'
import type { Stage, Stop, View, Who } from './world'

// Scene 1: a narrow alley at night — purple string lights, a flickering lamp
// post over the trash, a wet street — and the speakeasy's door on the right
// wall under a neon kraken (docs/tavern.md).

const LOOK: Look = {
  palette: [
    // night violets, dark to light
    '#06050b', '#0d0a17', '#151024', '#1d1533', '#271b44', '#332258', '#432a6e', '#563386', '#6d3fa0', '#8a50ba', '#a968d2', '#c88ce6', '#e6b8f6',
    // cold grays
    '#1b1d2b', '#272b3d', '#383d52', '#4f5469', '#6b7085', '#9095a8', '#c4c6d4',
    // magenta neon
    '#4e1640', '#7d2160', '#b0337f', '#e05aa6', '#ff9ad0',
    // teal and green
    '#0f3338', '#1b5e5f', '#2f9a8f', '#6fe0c8', '#1f3a2c', '#35604a',
    // warm lamp light
    '#2e1c16', '#4f2d1e', '#7a4527', '#a9642f', '#d68f3c', '#f2bd5a', '#ffe08a', '#fff4cf',
    // brick reds
    '#3a1a20', '#5a2a2b', '#7d3c33', '#a5523e',
    '#ffffff',
  ],
  ink: '#06050b',
  exposure: 1.3,
  vignette: 0.45,
}

const WALL_X = 2.8 // inner faces at ±WALL_X
const WALL_HEIGHT = 9
const NEAR_Z = 16 // the alley runs from the street (NEAR_Z) to a dead end (FAR_Z)
const FAR_Z = -12
const DOOR_Z = -6 // center of the door, on the right wall
const DOOR_WIDTH = 1.4
const DOOR_HEIGHT = 2.4
const SLOT_Y = 1.61
const LAMP_POST = new THREE.Vector3(-2.45, 0, 0.5)
const MANHOLE = new THREE.Vector3(0.7, 0, 1.6)

const STOPS: Stop[] = [
  { id: 'mouth', position: new THREE.Vector3(0.3, 1.6, 13.5), target: new THREE.Vector3(0, 2.4, 0) },
  { id: 'lamps', position: new THREE.Vector3(0.7, 1.6, 4.0), target: new THREE.Vector3(-1.6, 1.05, -1.0) },
  // Back from the door, so the neon kraken above it is in view.
  { id: 'door', position: new THREE.Vector3(-0.8, 1.6, -4.1), target: new THREE.Vector3(WALL_X, 1.95, DOOR_Z) },
]

// Close enough to knock, eye to eye with the slot.
const PEEK: View = { position: new THREE.Vector3(WALL_X - 1.3, 1.62, DOOR_Z), target: new THREE.Vector3(WALL_X + 1, 1.6, DOOR_Z) }
// Where the camera walks to once the door opens.
const THROUGH: View = { position: new THREE.Vector3(WALL_X + 1.2, 1.6, DOOR_Z), target: new THREE.Vector3(WALL_X + 4, 1.5, DOOR_Z) }

// The street mirror: puddles reflect fully, damp stones a little, grazing
// angles more than the ground at your feet. Reflections add light over the
// lit stones (puddles dim them a little), smear into vertical streaks and
// ripple in the rain. The output is premultiplied: see the blend below.
const WET_SHADER = {
  name: 'WetGround',
  uniforms: {
    color: { value: null },
    tDiffuse: { value: null },
    textureMatrix: { value: null },
    tMask: { value: null },
    maskRepeat: { value: new THREE.Vector2() },
    time: { value: 0 },
  },
  vertexShader: /* glsl */ `
    uniform mat4 textureMatrix;
    uniform vec2 maskRepeat;
    varying vec4 vReflect;
    varying vec2 vMask;
    varying vec3 vWorld;
    void main() {
      vReflect = textureMatrix * vec4(position, 1.0);
      vMask = uv * maskRepeat;
      vec4 world = modelMatrix * vec4(position, 1.0);
      vWorld = world.xyz;
      gl_Position = projectionMatrix * viewMatrix * world;
    }
  `,
  fragmentShader: /* glsl */ `
    uniform vec3 color;
    uniform sampler2D tDiffuse;
    uniform sampler2D tMask;
    uniform float time;
    varying vec4 vReflect;
    varying vec2 vMask;
    varying vec3 vWorld;
    void main() {
      float wet = texture2D(tMask, vMask).r;
      vec2 uv = vReflect.xy / vReflect.w;
      uv.x += sin(vWorld.z * 7.0 + time * 2.3) * 0.0025 * wet;
      float grazing = 1.0 - abs(normalize(cameraPosition - vWorld).y);
      float fresnel = 0.12 + 0.88 * grazing * grazing * grazing;
      // Streaks stretch far down the street and vanish at your feet.
      float reach = 0.0055 * grazing * grazing;
      vec3 reflection = texture2D(tDiffuse, uv).rgb;
      for (int i = 1; i <= 8; i++) {
        float offset = float(i) * reach;
        float weight = 1.0 - float(i) / 9.0;
        reflection = max(reflection, texture2D(tDiffuse, uv + vec2(0.0, offset)).rgb * weight);
        reflection = max(reflection, texture2D(tDiffuse, uv - vec2(0.0, offset)).rgb * weight);
      }
      reflection = min(reflection, vec3(2.0));
      gl_FragColor = vec4(reflection * color * wet * fresnel, wet * 0.45);
    }
  `,
}

// Puddles: white where the street holds water, gray where it is just damp.
function puddleTexture() {
  const size = 128
  const texture = canvasTexture(
    size,
    (ctx, rand) => {
      ctx.fillStyle = '#000'
      ctx.fillRect(0, 0, size, size)
      ctx.globalCompositeOperation = 'lighter'
      for (let i = 0; i < 16; i++) {
        const x = rand() * size
        const y = rand() * size
        const r = 8 + rand() * 24
        for (const [dx, dy] of [[0, 0], [size, 0], [-size, 0], [0, size], [0, -size]]) {
          const g = ctx.createRadialGradient(x + dx, y + dy, 0, x + dx, y + dy, r)
          g.addColorStop(0, 'rgb(255 255 255 / 0.7)')
          g.addColorStop(1, 'rgb(255 255 255 / 0)')
          ctx.fillStyle = g
          ctx.fillRect(x + dx - r, y + dy - r, r * 2, r * 2)
        }
      }
      const image = ctx.getImageData(0, 0, size, size)
      for (let i = 0; i < image.data.length; i += 4) {
        const t = Math.min(1, Math.max(0, (image.data[i] / 255 - 0.3) / 0.12))
        image.data[i] = image.data[i + 1] = image.data[i + 2] = Math.round((0.3 + 0.62 * t) * 255)
      }
      ctx.putImageData(image, 0, 0)
    },
    11,
  )
  texture.colorSpace = THREE.NoColorSpace
  return texture
}

// Drizzle drawn on the GPU: each streak falls and wraps around the alley's
// height, and fades out right at the eye and again into the distance.
function drizzle(rand: () => number) {
  const drops = 480
  const position = new Float32Array(drops * 6)
  const tail = new Float32Array(drops * 2)
  for (let i = 0; i < drops; i++) {
    const x = (rand() * 2 - 1) * WALL_X
    const y = rand() * WALL_HEIGHT
    const z = FAR_Z + rand() * (NEAR_Z - FAR_Z)
    position.set([x, y, z, x, y, z], i * 6)
    tail.set([0, 1], i * 2)
  }
  const geometry = new THREE.BufferGeometry()
  geometry.setAttribute('position', new THREE.BufferAttribute(position, 3))
  geometry.setAttribute('tail', new THREE.BufferAttribute(tail, 1))
  const material = new THREE.ShaderMaterial({
    uniforms: { time: { value: 0 }, color: { value: new THREE.Color('#a79ee6') } },
    vertexShader: /* glsl */ `
      attribute float tail;
      uniform float time;
      varying float vAlpha;
      void main() {
        vec3 p = position;
        p.y = mod(p.y - time * 7.5, ${WALL_HEIGHT.toFixed(1)}) + tail * 0.14;
        p.x += tail * 0.025;
        vec4 view = modelViewMatrix * vec4(p, 1.0);
        float depth = -view.z;
        vAlpha = smoothstep(2.0, 4.5, depth) * (1.0 - smoothstep(9.0, 17.0, depth));
        // The street's mirror camera sits below the ground: no rain in puddles,
        // or the streaks turn every drop into a bar.
        if (cameraPosition.y < 0.0) vAlpha = 0.0;
        gl_Position = projectionMatrix * view;
      }
    `,
    fragmentShader: /* glsl */ `
      uniform vec3 color;
      varying float vAlpha;
      void main() {
        gl_FragColor = vec4(color, vAlpha * 0.32);
      }
    `,
    transparent: true,
    depthWrite: false,
  })
  return { lines: new THREE.LineSegments(geometry, material), time: material.uniforms.time }
}

// A sagging wire with bulbs, wall to wall.
function stringLights(scene: THREE.Scene, from: THREE.Vector3, to: THREE.Vector3, sag: number, colors: THREE.Material[], halos: THREE.SpriteMaterial[]) {
  const points: THREE.Vector3[] = []
  const segments = 24
  for (let i = 0; i <= segments; i++) {
    const t = i / segments
    const p = new THREE.Vector3().lerpVectors(from, to, t)
    p.y -= sag * 4 * t * (1 - t)
    points.push(p)
  }
  scene.add(new THREE.Line(new THREE.BufferGeometry().setFromPoints(points), new THREE.LineBasicMaterial({ color: '#0a0812' })))
  const curve = new THREE.CatmullRomCurve3(points)
  const count = Math.round(from.distanceTo(to) / 0.42)
  const geometry = new THREE.SphereGeometry(0.05, 6, 4)
  for (let i = 1; i < count; i++) {
    const p = curve.getPointAt(i / count)
    const kind = i % 5 === 2 ? 1 : 0
    const bulbMesh = new THREE.Mesh(geometry, colors[kind])
    bulbMesh.position.copy(p).y -= 0.06
    const sprite = new THREE.Sprite(halos[kind])
    sprite.position.copy(bulbMesh.position)
    sprite.scale.setScalar(0.5)
    scene.add(bulbMesh, sprite)
  }
}

export interface Door {
  // A jolt on the door; the camera shake lives in the world.
  knock(): void
  // 0 closed → 1 open.
  slot(k: number): void
  open(k: number): void
  peek: View
  through: View
}

export function buildAlley(): Stage & { door: Door } {
  const scene = new THREE.Scene()
  scene.background = new THREE.Color('#0d0a1c')
  scene.fog = new THREE.FogExp2('#140d26', 0.042)
  const rand = random(7)
  const halo = haloTexture()

  const bricks = new THREE.MeshLambertMaterial({
    map: brickTexture(['#4b3138', '#523a40', '#45303a', '#573e44'], '#1a141e', 1),
  })
  // Double-sided: it also skins the open lamp shades.
  const darkMetal = new THREE.MeshStandardMaterial({ color: '#2a2c38', roughness: 0.5, metalness: 0.6, side: THREE.DoubleSide })
  const metal = new THREE.MeshStandardMaterial({ color: '#5a5e70', roughness: 0.45, metalness: 0.5 })
  const doorWood = new THREE.MeshLambertMaterial({ map: plankTexture(['#4a2c1c', '#52311f', '#432818'], '#1a0f08', 3) })
  const concrete = new THREE.MeshLambertMaterial({ color: '#4a4652' })

  // Street and walls.
  const groundLength = NEAR_Z - FAR_Z
  const groundZ = (NEAR_Z + FAR_Z) / 2
  const ground = box(WALL_X * 2, 0.1, groundLength, new THREE.MeshStandardMaterial({
    map: cobbleTexture(['#2b2a37', '#333240', '#29262f', '#383545'], '#121017', 2),
    roughness: 0.4,
    metalness: 0.15,
  }))
  scene.add(place(ground, 0, -0.05, groundZ))

  const wet = new Reflector(new THREE.PlaneGeometry(WALL_X * 2, groundLength), { shader: WET_SHADER, multisample: 0, color: '#c9b8ea', textureWidth: 1, textureHeight: 1 })
  const wetMaterial = wet.material as THREE.ShaderMaterial
  wetMaterial.uniforms.tMask.value = puddleTexture()
  wetMaterial.uniforms.maskRepeat.value.set((WALL_X * 2) / 4, groundLength / 4)
  wetMaterial.transparent = true
  wetMaterial.depthWrite = false
  wetMaterial.blending = THREE.CustomBlending
  wetMaterial.blendSrc = THREE.OneFactor
  wetMaterial.blendDst = THREE.OneMinusSrcAlphaFactor
  wet.rotation.x = -Math.PI / 2
  scene.add(place(wet, 0, 0.003, groundZ))

  const wallThickness = 0.4
  const wallCenter = WALL_X + wallThickness / 2
  scene.add(place(box(wallThickness, WALL_HEIGHT, groundLength, bricks), -wallCenter, WALL_HEIGHT / 2, groundZ))
  const doorNear = DOOR_Z + DOOR_WIDTH / 2
  const doorFar = DOOR_Z - DOOR_WIDTH / 2
  scene.add(place(box(wallThickness, WALL_HEIGHT, NEAR_Z - doorNear, bricks), wallCenter, WALL_HEIGHT / 2, (NEAR_Z + doorNear) / 2))
  scene.add(place(box(wallThickness, WALL_HEIGHT, doorFar - FAR_Z, bricks), wallCenter, WALL_HEIGHT / 2, (doorFar + FAR_Z) / 2))
  scene.add(place(box(wallThickness, WALL_HEIGHT - DOOR_HEIGHT, DOOR_WIDTH, bricks), wallCenter, (WALL_HEIGHT + DOOR_HEIGHT) / 2, DOOR_Z))
  scene.add(place(box(WALL_X * 2 + 0.8, 7, 0.4, bricks), 0, 3.5, FAR_Z - 0.2))

  // Night sky over the dead end: stars and a thin moon.
  const stars = new Float32Array(160 * 3)
  for (let i = 0; i < 160; i++) stars.set([(rand() - 0.5) * 70, 12 + rand() * 40, -20 - rand() * 50], i * 3)
  const starGeometry = new THREE.BufferGeometry().setAttribute('position', new THREE.BufferAttribute(stars, 3))
  scene.add(new THREE.Points(starGeometry, new THREE.PointsMaterial({ color: '#cfc6ff', size: 1, sizeAttenuation: false, fog: false })))
  const moon = new THREE.Group()
  moon.add(new THREE.Mesh(new THREE.CircleGeometry(1.6, 20), new THREE.MeshBasicMaterial({ color: new THREE.Color('#f6eccb').multiplyScalar(1.4), fog: false })))
  // The night sky bites the moon into a crescent.
  moon.add(place(new THREE.Mesh(new THREE.CircleGeometry(1.5, 20), new THREE.MeshBasicMaterial({ color: '#0d0a1c', fog: false })), 0.75, 0.35, 0.01))
  moon.position.set(3.5, 26, -56)
  moon.lookAt(0, 1.6, 13)
  const moonHalo = haloSprite(halo, '#8f7fd0', 12, 0.4)
  moonHalo.material.fog = false
  moonHalo.position.copy(moon.position)
  scene.add(moon, moonHalo)

  // Light: a cold fill, then the warm and purple sources.
  scene.add(new THREE.HemisphereLight('#4a3d86', '#140c20', 1.15))

  // The lamp post that flickers, over the trash cans.
  const lampPost = new THREE.Group()
  lampPost.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.06, 0.08, 3.5, 8), darkMetal), 0, 1.75, 0))
  lampPost.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.11, 0.13, 0.5, 8), darkMetal), 0, 0.25, 0))
  lampPost.add(place(box(0.9, 0.06, 0.06, darkMetal), 0.42, 3.45, 0))
  lampPost.add(place(new THREE.Mesh(new THREE.ConeGeometry(0.26, 0.22, 10, 1, true), darkMetal), 0.85, 3.35, 0))
  const postBulb = glow('#ffd08a', 6)
  const postBulbColor = postBulb.color.clone()
  lampPost.add(place(new THREE.Mesh(new THREE.SphereGeometry(0.09, 8, 6), postBulb), 0.85, 3.22, 0))
  const postLight = bulb(halo, '#ffad5c', 22, 10, 2.2)
  lampPost.add(place(postLight.group, 0.85, 3.1, 0))
  scene.add(place(lampPost, LAMP_POST.x, 0, LAMP_POST.z))

  // A wall lamp over the dumpster, near the street.
  const wallLamp = new THREE.Group()
  wallLamp.add(place(box(0.5, 0.05, 0.05, darkMetal), -0.25, 0.1, 0))
  wallLamp.add(place(new THREE.Mesh(new THREE.ConeGeometry(0.2, 0.18, 10, 1, true), darkMetal), -0.5, 0, 0))
  wallLamp.add(place(new THREE.Mesh(new THREE.SphereGeometry(0.07, 8, 6), glow('#ffcf8a', 6)), -0.5, -0.1, 0))
  const wallLight = bulb(halo, '#ffb066', 7, 6, 1.4)
  wallLamp.add(place(wallLight.group, -0.5, -0.2, 0))
  scene.add(place(wallLamp, WALL_X, 3.3, 8.6))

  // Purple string lights zigzag over the alley.
  const bulbColors = [glow('#b56dff', 5), glow('#ff6ad5', 5)]
  const bulbHalos = ['#9b5cff', '#ff5ccf'].map((color) => new THREE.SpriteMaterial({ map: halo, color, blending: THREE.AdditiveBlending, depthWrite: false, opacity: 0.55 }))
  const strands: Array<[number, number, number]> = [
    [13, 10.5, 4.7],
    [10.5, 7, 4.4],
    [7, 3.5, 4.8],
    [3.5, 0, 4.5],
    [0, -3.5, 4.7],
    [-3.5, -7.5, 4.4],
    [-7.5, -11, 4.8],
  ]
  strands.forEach(([z1, z2, y], i) => {
    const side = i % 2 ? 1 : -1
    stringLights(scene, new THREE.Vector3(side * WALL_X, y, z1), new THREE.Vector3(-side * WALL_X, y + 0.2, z2), 0.7, bulbColors, bulbHalos)
  })
  const purpleLights = [10, 3, -4, -10].map((z) => {
    const light = new THREE.PointLight('#a35cff', 9, 10, 2)
    light.position.set(0, 4.1, z)
    scene.add(light)
    return light
  })

  // Windows: a few lit, most dark.
  const litWarm = glow('#ffc874', 1.3)
  const litViolet = glow('#b88cff', 1.1)
  const unlit = new THREE.MeshStandardMaterial({ color: '#141226', roughness: 0.15, metalness: 0.6 })
  const frame = new THREE.MeshLambertMaterial({ color: '#1c1720' })
  const windows: Array<[side: number, z: number, y: number, pane: THREE.Material]> = [
    [-1, 6, 3.6, litWarm],
    [-1, 6, 6.6, unlit],
    [-1, -1.5, 6.4, litViolet],
    [-1, -8, 3.8, unlit],
    [-1, -8, 6.8, litWarm],
    [1, 12, 6.5, unlit],
    [1, 5, 6.2, litWarm],
    [1, -2, 5.2, unlit],
    [1, -9.5, 4.2, litViolet],
  ]
  for (const [side, z, y, pane] of windows) {
    const x = side * (WALL_X - 0.02)
    scene.add(place(box(0.08, 1.3, 0.95, frame), x, y, z))
    scene.add(place(box(0.04, 1.1, 0.75, pane), x - side * 0.03, y, z))
    scene.add(place(box(0.05, 1.1, 0.05, frame), x - side * 0.05, y, z))
    scene.add(place(box(0.05, 0.05, 0.75, frame), x - side * 0.05, y + 0.1, z))
    scene.add(place(box(0.2, 0.06, 1.05, concrete), x - side * 0.08, y - 0.68, z))
  }

  // Fire escape on the left wall.
  const escape = new THREE.Group()
  for (const y of [3.3, 6.3]) {
    escape.add(place(box(0.95, 0.05, 3.2, darkMetal), 0.47, y, 0))
    escape.add(place(box(0.04, 0.04, 3.2, darkMetal), 0.92, y + 0.9, 0))
    escape.add(place(box(0.04, 0.04, 3.2, darkMetal), 0.92, y + 0.45, 0))
    for (let z = -1.6; z <= 1.6; z += 0.4) escape.add(place(box(0.03, 0.9, 0.03, darkMetal), 0.92, y + 0.45, z))
  }
  for (const z of [1.1, 1.5]) escape.add(place(box(0.04, 3, 0.04, darkMetal), 0.75, 4.8, z))
  for (let y = 3.5; y < 6.3; y += 0.3) escape.add(place(box(0.04, 0.03, 0.4, darkMetal), 0.75, y, 1.3))
  scene.add(place(escape, -WALL_X, 0, 8.5))

  // Pipes and an AC unit that drips.
  for (const [x, z] of [[-WALL_X + 0.08, 2.4], [WALL_X - 0.08, 10.2], [WALL_X - 0.08, -10.4]]) {
    scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.06, 0.06, WALL_HEIGHT, 8), metal), x, WALL_HEIGHT / 2, z))
  }
  scene.add(place(box(0.55, 0.5, 0.75, metal), -WALL_X + 0.28, 4.9, -3.2))
  scene.add(place(box(0.02, 0.36, 0.6, darkMetal), -WALL_X + 0.56, 4.9, -3.2))

  // Trash under the lamp post: cans, bags, boxes — and a cat on a lid.
  const canMetal = new THREE.MeshLambertMaterial({ color: '#767c93' })
  const canGeometry = new THREE.CylinderGeometry(0.28, 0.24, 0.74, 12)
  const lidGeometry = new THREE.CylinderGeometry(0.31, 0.31, 0.05, 12)
  for (const [x, z] of [[-2.3, -0.9], [-2.25, -0.25]]) {
    scene.add(place(new THREE.Mesh(canGeometry, canMetal), x, 0.37, z))
    scene.add(place(new THREE.Mesh(lidGeometry, canMetal), x, 0.76, z))
  }
  const loose = place(new THREE.Mesh(lidGeometry, darkMetal), -1.6, 0.2, 0.2)
  loose.rotation.set(1.2, 0, 0.3)
  scene.add(loose)
  const bag = new THREE.MeshStandardMaterial({ color: '#191a22', roughness: 0.25, metalness: 0.1 })
  for (const [x, z, s] of [[-2.35, -1.65, 0.34], [-1.95, -1.4, 0.27], [-2.45, -2.05, 0.3]]) {
    const mesh = place(new THREE.Mesh(new THREE.SphereGeometry(s, 8, 6), bag), x, s * 0.75, z)
    mesh.scale.set(1, 0.8, 1.1)
    scene.add(mesh)
  }
  const cardboard = new THREE.MeshLambertMaterial({ color: '#6b4a2e' })
  scene.add(place(box(0.6, 0.45, 0.5, cardboard), -2.2, 0.23, -2.4, 0.3))
  scene.add(place(box(0.45, 0.35, 0.45, cardboard), -2.25, 0.63, -2.35, -0.2))

  const dumpster = new THREE.MeshLambertMaterial({ color: '#28453a' })
  scene.add(place(box(0.95, 1.1, 1.9, dumpster), 2.3, 0.62, 7))
  const dumpsterLid = place(box(1.0, 0.06, 1.95, dumpster), 2.25, 1.22, 7)
  dumpsterLid.rotation.z = 0.12
  scene.add(dumpsterLid)
  scene.add(place(box(0.6, 0.45, 0.5, cardboard), 1.95, 0.23, 5.6, 0.3))

  const cat = new THREE.Group()
  const fur = new THREE.MeshLambertMaterial({ color: '#0b0a10' })
  const catBody = new THREE.Mesh(new THREE.SphereGeometry(0.12, 8, 6), fur)
  catBody.scale.set(0.9, 1.1, 1.1)
  cat.add(place(catBody, 0, 0.12, 0))
  cat.add(place(new THREE.Mesh(new THREE.SphereGeometry(0.08, 8, 6), fur), 0, 0.3, 0.05))
  const catEyes: THREE.Mesh[] = []
  for (const x of [-0.045, 0.045]) {
    cat.add(place(new THREE.Mesh(new THREE.ConeGeometry(0.03, 0.07, 4), fur), x, 0.39, 0.04))
    const eye = place(box(0.02, 0.015, 0.01, glow('#a8ff6a', 4)), x * 0.8, 0.31, 0.125)
    catEyes.push(eye)
    cat.add(eye)
  }
  const tail = new THREE.Group()
  tail.add(place(box(0.03, 0.03, 0.32, fur), 0, 0, -0.16))
  cat.add(place(tail, 0.06, 0.05, -0.08, 0.6))
  scene.add(place(cat, -2.3, 0.79, -0.9, 0.7))
  let catPoke = -10 // when the cat was last addressed (seconds)
  let clock = 0

  // A manhole that steams.
  scene.add(place(new THREE.Mesh(new THREE.CylinderGeometry(0.42, 0.42, 0.02, 14), darkMetal), MANHOLE.x, 0.006, MANHOLE.z))
  const puffs = Array.from({ length: 8 }, (_, i) => {
    const sprite = new THREE.Sprite(new THREE.SpriteMaterial({ map: halo, color: '#7d72aa', transparent: true, depthWrite: false, opacity: 0 }))
    scene.add(sprite)
    return { sprite, phase: i / 8 }
  })

  // The door: frame, step, red lamp, the neon kraken, and the slot.
  scene.add(place(box(0.14, DOOR_HEIGHT + 0.16, 0.14, darkMetal), WALL_X - 0.04, DOOR_HEIGHT / 2 + 0.08, doorFar - 0.07))
  scene.add(place(box(0.14, DOOR_HEIGHT + 0.16, 0.14, darkMetal), WALL_X - 0.04, DOOR_HEIGHT / 2 + 0.08, doorNear + 0.07))
  scene.add(place(box(0.16, 0.16, DOOR_WIDTH + 0.3, darkMetal), WALL_X - 0.04, DOOR_HEIGHT + 0.08, DOOR_Z))
  scene.add(place(box(0.55, 0.12, DOOR_WIDTH + 0.4, concrete), WALL_X - 0.27, 0.06, DOOR_Z))
  const doorLamp = bulb(halo, '#ff4a3a', 7, 4.5, 0.8)
  scene.add(place(new THREE.Mesh(new THREE.SphereGeometry(0.06, 8, 6), glow('#ff5a42', 6)), WALL_X - 0.12, DOOR_HEIGHT + 0.26, doorNear + 0.25))
  scene.add(place(doorLamp.group, WALL_X - 0.2, DOOR_HEIGHT + 0.24, doorNear + 0.25))

  const sign = neonKraken(halo, '#d06bff')
  const signLight = new THREE.PointLight('#c45cff', 6, 5, 2)
  signLight.position.set(0, 0.6, 0.6)
  sign.group.add(signLight)
  scene.add(place(sign.group, WALL_X - 0.06, DOOR_HEIGHT + 0.36, DOOR_Z, -Math.PI / 2))

  // The door swings on its hinge (far edge) into a warm corridor.
  const door = new THREE.Group()
  const thick = 0.08
  const slotBottom = SLOT_Y - 0.09
  const slotTop = SLOT_Y + 0.09
  const slotHalf = 0.18
  door.add(place(box(thick, slotBottom, DOOR_WIDTH, doorWood), 0, slotBottom / 2, DOOR_WIDTH / 2))
  door.add(place(box(thick, DOOR_HEIGHT - slotTop, DOOR_WIDTH, doorWood), 0, (DOOR_HEIGHT + slotTop) / 2, DOOR_WIDTH / 2))
  const sideWidth = DOOR_WIDTH / 2 - slotHalf
  door.add(place(box(thick, slotTop - slotBottom, sideWidth, doorWood), 0, SLOT_Y, sideWidth / 2))
  door.add(place(box(thick, slotTop - slotBottom, sideWidth, doorWood), 0, SLOT_Y, DOOR_WIDTH - sideWidth / 2))
  for (const y of [0.35, 1.2, 2.1]) door.add(place(box(0.02, 0.07, DOOR_WIDTH, darkMetal), -thick / 2 - 0.01, y, DOOR_WIDTH / 2))
  for (const y of [0.35, 1.2, 2.1]) {
    for (const z of [0.12, 0.5, 0.9, 1.28]) door.add(place(box(0.03, 0.03, 0.03, metal), -thick / 2 - 0.025, y, z))
  }
  for (const dy of [-1, 1]) door.add(place(box(0.02, 0.03, slotHalf * 2 + 0.06, darkMetal), -thick / 2 - 0.01, SLOT_Y + dy * (slotTop - SLOT_Y + 0.015), DOOR_WIDTH / 2))
  for (const dz of [-1, 1]) door.add(place(box(0.02, slotTop - slotBottom, 0.03, darkMetal), -thick / 2 - 0.01, SLOT_Y, DOOR_WIDTH / 2 + dz * (slotHalf + 0.015)))
  const slotCover = place(box(0.025, 0.2, slotHalf * 2 + 0.02, metal), -thick / 2 - 0.022, SLOT_Y, DOOR_WIDTH / 2)
  door.add(slotCover)
  const hingeX = WALL_X + 0.16
  door.position.set(hingeX, 0, doorFar)
  scene.add(door)

  // Behind the door: the corridor, its light, and the doorman's eyes.
  const corridor = new THREE.Group()
  const warmBricks = new THREE.MeshLambertMaterial({ map: brickTexture(['#7a3324', '#84391f', '#6e2e20'], '#2a140c', 5), side: THREE.BackSide })
  corridor.add(place(box(2.6, 2.8, DOOR_WIDTH + 0.2, warmBricks), 1.3, 1.4, 0))
  const corridorLight = new THREE.PointLight('#ff9a4a', 0, 5, 2)
  corridorLight.position.set(1.4, 2.2, 0)
  corridor.add(corridorLight)
  const doorman = new THREE.Group()
  doorman.add(place(box(0.3, 0.38, 0.28, new THREE.MeshLambertMaterial({ color: '#2a1810' })), 0, 0, 0))
  const doormanEyes = new THREE.Group()
  for (const z of [-0.07, 0.07]) doormanEyes.add(place(box(0.02, 0.025, 0.05, glow('#ffd27a', 3)), -0.16, 0.02, z))
  doorman.add(doormanEyes)
  corridor.add(place(doorman, 0.5, SLOT_Y - 0.02, 0))
  corridor.position.set(WALL_X + 0.4, 0, DOOR_Z)
  scene.add(corridor)

  const rain = drizzle(rand)
  scene.add(rain.lines)

  let knockAt = -1
  let pendingKnock = false
  let slotOpen = 0
  let doorOpen = 0

  const steam = (time: number) => {
    for (const { sprite, phase } of puffs) {
      const k = (time * 0.11 + phase) % 1
      sprite.position.set(MANHOLE.x + Math.sin(k * 4 + phase * 9) * 0.3 * k, 0.15 + k * 3, MANHOLE.z + Math.cos(k * 3 + phase * 7) * 0.25 * k)
      sprite.scale.setScalar(0.7 + k * 2.4)
      sprite.material.opacity = Math.sin(k * Math.PI) * 0.2
    }
  }
  // Under reduced motion the steam holds still.
  steam(0)

  return {
    scene,
    look: LOOK,
    stops: STOPS,
    door: {
      knock() {
        pendingKnock = true
      },
      slot(k: number) {
        slotOpen = k
        slotCover.position.z = DOOR_WIDTH / 2 + k * (slotHalf * 2 + 0.04)
      },
      open(k: number) {
        doorOpen = k
        door.rotation.y = k * k * (3 - 2 * k) * 1.75
      },
      peek: PEEK,
      through: THROUGH,
    },
    resize(width: number, height: number) {
      wet.getRenderTarget().setSize(width, height)
    },
    poke(who: Who) {
      if (who === 'cat') catPoke = clock
    },
    update(time: number, _delta: number, motion: boolean) {
      clock = time
      if (pendingKnock) {
        knockAt = time
        pendingKnock = false
      }
      const since = time - knockAt
      door.position.x = hingeX + (since < 0.15 ? Math.sin(since * 40) * 0.008 : 0)
      corridorLight.intensity = 1.5 * slotOpen + 14 * doorOpen
      doorman.visible = doorOpen < 0.3

      rain.lines.visible = motion
      if (!motion) return
      rain.time.value = time
      wetMaterial.uniforms.time.value = time
      steam(time)

      // The lamp post buzzes and drops out now and then.
      const flicker = Math.sin(time * 37) > 0.96 && Math.sin(time * 1.3) > 0.55
      postLight.light.intensity = flicker ? 5 : 22
      postLight.halo.material.opacity = flicker ? 0.12 : 0.55
      postBulb.color.copy(postBulbColor).multiplyScalar(flicker ? 0.12 : 1)
      // The neon stutters once in a while.
      const stutter = Math.sin(time * 23) > 0.98 && Math.sin(time * 0.7) > 0.3
      sign.neon.color.copy(sign.base).multiplyScalar(stutter ? 0.35 : 1)
      signLight.intensity = stutter ? 2 : 6
      purpleLights.forEach((light, i) => (light.intensity = 9 + Math.sin(time * 2 + i * 1.7) * 1.2))

      // Addressed, the cat sits up, flicks its tail fast and stares.
      const poked = time - catPoke
      const stare = poked < 2.5
      cat.position.y = 0.79 + (poked < 0.5 ? Math.sin(poked * Math.PI * 2) * 0.05 : 0)
      tail.rotation.y = Math.sin(time * (stare ? 9 : 1.7)) * 0.5
      const catBlink = !stare && time % 4.3 < 0.12
      const doormanBlink = time % 3.1 < 0.1
      catEyes.forEach((eye) => (eye.scale.y = catBlink ? 0.1 : 1))
      doormanEyes.scale.y = doormanBlink ? 0.1 : 1
    },
    dispose() {
      wet.dispose()
    },
  }
}
