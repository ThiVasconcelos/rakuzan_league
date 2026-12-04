import * as THREE from 'three'

// Building blocks shared by the alley and the tavern: seeded procedural
// textures, boxes textured at world scale, lights with halos, the neon
// kraken, and cleanup.

// Texture pixels per meter. The frame is ~216 rows, so a wall 4 m away gets
// ~50 rows per meter: one texel is about one screen pixel, and a 1-texel
// mortar line survives instead of averaging into noise.
const TEXELS = 64

// Deterministic randomness, so the scene looks the same on every visit.
export function random(seed: number): () => number {
  let a = seed >>> 0
  return () => {
    a = (a + 0x6d2b79f5) >>> 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

function pick<T>(items: readonly T[], rand: () => number): T {
  return items[Math.floor(rand() * items.length)]
}

// A tiling canvas texture with crisp texels; `size` pixels span one repeat.
export function canvasTexture(size: number, draw: (ctx: CanvasRenderingContext2D, rand: () => number) => void, seed = 0) {
  const canvas = document.createElement('canvas')
  canvas.width = size
  canvas.height = size
  const ctx = canvas.getContext('2d')!
  draw(ctx, random(seed))
  const texture = new THREE.CanvasTexture(canvas)
  texture.colorSpace = THREE.SRGBColorSpace
  texture.wrapS = THREE.RepeatWrapping
  texture.wrapT = THREE.RepeatWrapping
  texture.magFilter = THREE.NearestFilter
  texture.minFilter = THREE.NearestMipmapLinearFilter
  return texture
}

// Scatter lighter and darker pixels over a rectangle.
function speckle(ctx: CanvasRenderingContext2D, rand: () => number, x: number, y: number, w: number, h: number, amount: number) {
  for (let i = 0; i < w * h * amount; i++) {
    ctx.fillStyle = rand() < 0.5 ? 'rgb(0 0 0 / 0.2)' : 'rgb(255 255 255 / 0.1)'
    ctx.fillRect(x + Math.floor(rand() * w), y + Math.floor(rand() * h), 1, 1)
  }
}

// Fills a rectangle that may cross the right edge, wrapping it to the left.
function wrapRect(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number) {
  ctx.fillRect(x, y, w, h)
  if (x + w > TEXELS) ctx.fillRect(x - TEXELS, y, w, h)
}

// One meter of brick wall: 8 courses of 4 bricks, running bond, beveled.
export function brickTexture(bricks: readonly string[], mortar: string, seed: number) {
  return canvasTexture(
    TEXELS,
    (ctx, rand) => {
      ctx.fillStyle = mortar
      ctx.fillRect(0, 0, TEXELS, TEXELS)
      for (let row = 0; row < 8; row++) {
        const y = row * 8
        for (let col = 0; col < 4; col++) {
          const x = col * 16 + (row % 2) * 8 + 1
          ctx.fillStyle = pick(bricks, rand)
          wrapRect(ctx, x, y + 1, 15, 7)
          ctx.fillStyle = 'rgb(255 255 255 / 0.13)'
          wrapRect(ctx, x, y + 1, 15, 1)
          ctx.fillStyle = 'rgb(0 0 0 / 0.22)'
          wrapRect(ctx, x, y + 7, 15, 1)
          wrapRect(ctx, x + 14, y + 2, 1, 5)
          if (rand() < 0.2) {
            // A chipped corner.
            ctx.fillStyle = mortar
            wrapRect(ctx, x + (rand() < 0.5 ? 0 : 13), y + (rand() < 0.5 ? 1 : 6), 2, 1)
          }
        }
      }
      speckle(ctx, rand, 0, 0, TEXELS, TEXELS, 0.035)
    },
    seed,
  )
}

// One meter of rounded cobblestones.
export function cobbleTexture(stones: readonly string[], gap: string, seed: number) {
  return canvasTexture(
    TEXELS,
    (ctx, rand) => {
      ctx.fillStyle = gap
      ctx.fillRect(0, 0, TEXELS, TEXELS)
      for (let row = 0; row < 8; row++) {
        const y = row * 8
        let x = Math.floor(rand() * 6)
        const end = x + TEXELS
        while (x < end) {
          const w = Math.min(6 + Math.floor(rand() * 5), end - x)
          ctx.fillStyle = pick(stones, rand)
          for (const dx of [0, -TEXELS]) {
            ctx.beginPath()
            ctx.roundRect(x + dx + 1, y + 1, w - 1, 7, 2)
            ctx.fill()
          }
          ctx.fillStyle = 'rgb(255 255 255 / 0.1)'
          wrapRect(ctx, (x + 2) % TEXELS, y + 1, Math.max(1, w - 4), 1)
          x += w
        }
      }
      speckle(ctx, rand, 0, 0, TEXELS, TEXELS, 0.05)
    },
    seed,
  )
}

// One meter of planks running along u: 8 boards with grain, seams and nails.
export function plankTexture(woods: readonly string[], seam: string, seed: number) {
  return canvasTexture(
    TEXELS,
    (ctx, rand) => {
      for (let row = 0; row < 8; row++) {
        const y = row * 8
        ctx.fillStyle = pick(woods, rand)
        ctx.fillRect(0, y, TEXELS, 8)
        for (let g = 0; g < 3; g++) {
          ctx.fillStyle = 'rgb(0 0 0 / 0.16)'
          wrapRect(ctx, Math.floor(rand() * TEXELS), y + 2 + Math.floor(rand() * 5), 6 + Math.floor(rand() * 20), 1)
        }
        ctx.fillStyle = 'rgb(255 255 255 / 0.08)'
        ctx.fillRect(0, y, TEXELS, 1)
        ctx.fillStyle = seam
        ctx.fillRect(0, y + 7, TEXELS, 1)
        const cut = Math.floor(rand() * TEXELS)
        ctx.fillRect(cut, y, 1, 8)
        ctx.fillStyle = 'rgb(0 0 0 / 0.5)'
        ctx.fillRect((cut + 2) % TEXELS, y + 2, 1, 1)
        ctx.fillRect((cut + 2) % TEXELS, y + 5, 1, 1)
      }
    },
    seed,
  )
}

// Soft white blob for light halos, glows and steam; the sprite color tints it.
export function haloTexture() {
  const texture = canvasTexture(64, (ctx) => {
    const g = ctx.createRadialGradient(32, 32, 0, 32, 32, 32)
    g.addColorStop(0, 'rgb(255 255 255 / 1)')
    g.addColorStop(0.25, 'rgb(255 255 255 / 0.35)')
    g.addColorStop(1, 'rgb(255 255 255 / 0)')
    ctx.fillStyle = g
    ctx.fillRect(0, 0, 64, 64)
  })
  texture.magFilter = THREE.LinearFilter
  texture.minFilter = THREE.LinearMipmapLinearFilter
  return texture
}

// A box whose UVs are in meters, so tiled textures keep their scale on any size.
export function box(w: number, h: number, d: number, material: THREE.Material | THREE.Material[]) {
  const geometry = new THREE.BoxGeometry(w, h, d)
  const uv = geometry.getAttribute('uv')
  // Face order: +x, -x, +y, -y, +z, -z.
  const sizes = [
    [d, h],
    [d, h],
    [w, d],
    [w, d],
    [w, h],
    [w, h],
  ]
  for (let i = 0; i < uv.count; i++) {
    const [su, sv] = sizes[Math.floor(i / 4)]
    uv.setXY(i, uv.getX(i) * su, uv.getY(i) * sv)
  }
  return new THREE.Mesh(geometry, material)
}

export function place<T extends THREE.Object3D>(object: T, x: number, y: number, z: number, rotationY = 0): T {
  object.position.set(x, y, z)
  object.rotation.y = rotationY
  return object
}

// A glowing color for unlit bulbs and flames; values above 1 read as bright.
export function glow(hex: string, strength: number) {
  return new THREE.MeshBasicMaterial({ color: new THREE.Color(hex).multiplyScalar(strength) })
}

export function haloSprite(halo: THREE.Texture, hex: string, size: number, opacity = 0.55) {
  const sprite = new THREE.Sprite(
    new THREE.SpriteMaterial({ map: halo, color: hex, blending: THREE.AdditiveBlending, depthWrite: false, transparent: true, opacity }),
  )
  sprite.scale.setScalar(size)
  return sprite
}

export interface Light {
  group: THREE.Group
  light: THREE.PointLight
  halo: THREE.Sprite
}

// A bulb with its light and a halo sprite.
export function bulb(halo: THREE.Texture, hex: string, intensity: number, distance: number, haloSize: number): Light {
  const group = new THREE.Group()
  const light = new THREE.PointLight(hex, intensity, distance, 2)
  const sprite = haloSprite(halo, hex, haloSize)
  group.add(light, sprite)
  return { group, light, halo: sprite }
}

// The Kraken's mark in neon tubes, about 1 m tall, facing +z. Its material
// is returned so the caller can make it flicker.
export function neonKraken(halo: THREE.Texture, hex: string) {
  const neon = glow(hex, 4)
  const group = new THREE.Group()
  const tube = (points: number[][], closed = false) => {
    const curve = new THREE.CatmullRomCurve3(points.map(([x, y]) => new THREE.Vector3(x, y, 0)), closed)
    return new THREE.Mesh(new THREE.TubeGeometry(curve, 40, 0.018, 4, closed), neon)
  }
  // Mantle: a tall dome narrowing into the head.
  group.add(tube([[0, 0.98], [0.2, 0.9], [0.27, 0.68], [0.2, 0.46], [0.15, 0.32], [-0.15, 0.32], [-0.2, 0.46], [-0.27, 0.68], [-0.2, 0.9]], true))
  // Eyes.
  for (const x of [-0.08, 0.08]) group.add(place(new THREE.Mesh(new THREE.SphereGeometry(0.035, 6, 4), neon), x, 0.42, 0))
  // Six tentacles curling outward.
  for (const side of [-1, 1]) {
    for (const [root, reach, curl] of [[0.04, 0.16, 0.42], [0.1, 0.32, 0.3], [0.14, 0.46, 0.16]]) {
      group.add(
        tube([
          [side * root, 0.32],
          [side * (root + reach * 0.35), 0.18 - curl * 0.2],
          [side * (root + reach * 0.8), 0.06 - curl * 0.1],
          [side * (root + reach), 0.04 + curl * 0.25],
          [side * (root + reach * 0.75), 0.1 + curl * 0.32],
        ]),
      )
    }
  }
  group.add(place(haloSprite(halo, hex, 2.2, 0.35), 0, 0.55, 0.05))
  return { group, neon, base: neon.color.clone() }
}

// Frees every geometry, material and texture under an object.
export function disposeTree(root: THREE.Object3D) {
  const textures = new Set<THREE.Texture>()
  const collect = (value: unknown) => {
    if (value instanceof THREE.Texture) textures.add(value)
  }
  root.traverse((object) => {
    if (object instanceof THREE.Mesh || object instanceof THREE.Points || object instanceof THREE.Line || object instanceof THREE.Sprite) {
      if (!(object instanceof THREE.Sprite)) object.geometry.dispose()
      const materials: THREE.Material[] = Array.isArray(object.material) ? object.material : [object.material]
      for (const material of materials) {
        Object.values(material).forEach(collect)
        if (material instanceof THREE.ShaderMaterial) Object.values(material.uniforms).forEach((u) => collect(u.value))
        material.dispose()
      }
    }
  })
  textures.forEach((texture) => texture.dispose())
}
