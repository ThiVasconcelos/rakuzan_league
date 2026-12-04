#!/usr/bin/env node
// Converts champions' base skins from CommunityDragon into small GLBs for
// the tavern scene (docs/tavern.md). Only data files are downloaded — the
// skin's properties (.bin.json), the mesh (.skn) and its textures (.png);
// parsing and encoding are done here, with no dependencies.
//
//   node tools/tavern/skn2glb.mjs [champion...]   # default: the tavern's regulars
//
// Output: web/public/tavern/models/<champion>.glb — bind pose, unskinned,
// feet at y = 0, centered on x/z, facing +z, in meters, at the skin's
// in-game scale. One primitive per texture. Submeshes the game hides by
// default, and submeshes drawn with a special material (scrolling effects),
// are left out. CommunityDragon does not serve skeletons (.skl) or
// animations (.anm), so there is no rig and no idle animation yet.

import { mkdir, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { deflateSync, inflateSync } from 'node:zlib'

// Pinned patch: "latest" moves under us. Bump it on purpose.
const PATCH = '16.23'
const CDRAGON = `https://raw.communitydragon.org/${PATCH}/game`
const CHAMPIONS = ['garen', 'gragas', 'kaisa', 'velkoz', 'samira', 'sivir']
// Submeshes left out on purpose: loose weapons that rest at the feet in the
// bind pose (the holstered ones are part of the body).
const DROP = { samira: ['pistol', 'revolver', 'sword'] }

// League units are about a centimeter.
const UNIT = 0.01
// The frame is ~216 rows and a champion fills at most ~150 of them; a
// bigger texture only costs download time.
const TEXTURE_SIZE = 256

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..')

async function download(path) {
  const res = await fetch(`${CDRAGON}/${path}`)
  if (!res.ok) throw new Error(`${path}: HTTP ${res.status}`)
  return Buffer.from(await res.arrayBuffer())
}

// Game paths are case-insensitive; CommunityDragon serves them lowercase,
// with textures converted to PNG.
const servedPath = (path) => path.toLowerCase().replace(/\.(tex|dds)$/, '.png')

// --- Skin properties ----------------------------------------------------------
// The skin's .bin, as JSON: mesh, default texture, per-submesh overrides,
// submeshes hidden by default and the in-game scale.
async function skinOf(champion) {
  const bin = JSON.parse(await download(`data/characters/${champion}/skins/skin0.bin.json`))
  const skin = Object.values(bin).find((entry) => entry?.skinMeshProperties)?.skinMeshProperties
  if (!skin) throw new Error(`${champion}: no skinMeshProperties in skin0.bin.json`)
  const textures = new Map()
  const special = new Set()
  for (const override of skin.materialOverride ?? []) {
    if (override.texture) textures.set(override.submesh.toLowerCase(), servedPath(override.texture))
    else special.add(override.submesh.toLowerCase())
  }
  const hidden = new Set([...(skin.initialSubmeshToHide ?? '').toLowerCase().split(/[\s,]+/).filter(Boolean), ...(DROP[champion] ?? [])])
  return {
    mesh: servedPath(skin.simpleSkin),
    // Submesh name → texture path, or null when it is not drawn.
    textureOf: (submesh) => {
      const name = submesh.toLowerCase()
      if (hidden.has(name) || special.has(name)) return null
      return textures.get(name) ?? servedPath(skin.texture)
    },
    scale: (skin.skinScale ?? 1) * UNIT,
  }
}

// --- SKN -------------------------------------------------------------------
// Layout (LeagueToolkit's SkinnedMesh): magic 0x00112233, u16 major, u16 minor.
// v0: u32 indexCount, u32 vertexCount. v2/v4: u32 rangeCount, ranges
// (64-byte name, u32 startVertex, vertexCount, startIndex, indexCount),
// [v4: u32 flags], u32 indexCount, u32 vertexCount, [v4: u32 vertexSize,
// u32 vertexType, 6 × f32 box, 4 × f32 sphere]. Then u16 indices and
// vertices: f32×3 position, u8×4 bones, f32×4 weights, f32×3 normal,
// f32×2 uv, [color u8×4], [tangent f32×4].
function parseSkn(buf) {
  let o = 0
  const u16 = () => ((o += 2), buf.readUInt16LE(o - 2))
  const u32 = () => ((o += 4), buf.readUInt32LE(o - 4))
  const f32 = () => ((o += 4), buf.readFloatLE(o - 4))

  if (u32() !== 0x00112233) throw new Error('not a .skn file')
  const major = u16()
  const minor = u16()
  if (![0, 2, 4].includes(major) || (major !== 0 && minor !== 1)) {
    throw new Error(`unsupported .skn version ${major}.${minor}`)
  }

  const ranges = []
  let vertexSize = 52
  if (major !== 0) {
    const count = u32()
    for (let i = 0; i < count; i++) {
      const name = buf.toString('latin1', o, o + 64).replace(/\0.*$/s, '')
      o += 64
      ranges.push({ name, startVertex: u32(), vertexCount: u32(), startIndex: u32(), indexCount: u32() })
    }
    if (major === 4) u32() // flags
  }
  const indexCount = u32()
  const vertexCount = u32()
  if (major === 4) {
    vertexSize = u32()
    u32() // vertex type, implied by the size
    o += 10 * 4 // bounding box and sphere
  }
  if (ranges.length === 0) ranges.push({ name: '', startVertex: 0, vertexCount, startIndex: 0, indexCount })

  const indices = new Uint16Array(indexCount)
  for (let i = 0; i < indexCount; i++) indices[i] = u16()

  const position = new Float32Array(vertexCount * 3)
  const normal = new Float32Array(vertexCount * 3)
  const uv = new Float32Array(vertexCount * 2)
  for (let v = 0; v < vertexCount; v++) {
    const start = o
    position.set([f32(), f32(), f32()], v * 3)
    o += 4 + 16 // bone indices and weights: the bind pose needs neither
    normal.set([f32(), f32(), f32()], v * 3)
    uv.set([f32(), f32()], v * 2)
    o = start + vertexSize
  }
  return { ranges, indices, position, normal, uv }
}

// Keeps the drawn submeshes, grouped by texture, with their vertices
// packed together. Indices in a .skn are absolute; ranges own disjoint
// vertex spans.
function pickSubmeshes(skn, textureOf) {
  const groups = new Map()
  for (const range of skn.ranges) {
    const texture = textureOf(range.name)
    if (!texture) continue
    if (!groups.has(texture)) groups.set(texture, [])
    groups.get(texture).push(range)
  }
  const kept = [...groups.values()].flat()
  const vertexCount = kept.reduce((n, r) => n + r.vertexCount, 0)
  const position = new Float32Array(vertexCount * 3)
  const normal = new Float32Array(vertexCount * 3)
  const uv = new Float32Array(vertexCount * 2)
  const primitives = []
  let base = 0
  for (const [texture, ranges] of groups) {
    const indices = []
    for (const r of ranges) {
      position.set(skn.position.subarray(r.startVertex * 3, (r.startVertex + r.vertexCount) * 3), base * 3)
      normal.set(skn.normal.subarray(r.startVertex * 3, (r.startVertex + r.vertexCount) * 3), base * 3)
      uv.set(skn.uv.subarray(r.startVertex * 2, (r.startVertex + r.vertexCount) * 2), base * 2)
      for (let i = r.startIndex; i < r.startIndex + r.indexCount; i++) {
        const index = skn.indices[i] - r.startVertex
        if (index < 0 || index >= r.vertexCount) throw new Error(`submesh ${r.name}: index outside its vertices`)
        indices.push(base + index)
      }
      base += r.vertexCount
    }
    primitives.push({ texture, indices: Uint16Array.from(indices) })
  }
  return { position, normal, uv, primitives }
}

// League is left-handed: mirror x (and flip the winding to keep faces
// outward), then feet on the ground, centered, in meters.
function toGltfSpace(mesh, scale) {
  const { position, normal, primitives } = mesh
  const min = [Infinity, Infinity, Infinity]
  const max = [-Infinity, -Infinity, -Infinity]
  for (let i = 0; i < position.length; i += 3) {
    position[i] = -position[i]
    normal[i] = -normal[i]
    for (let a = 0; a < 3; a++) {
      min[a] = Math.min(min[a], position[i + a])
      max[a] = Math.max(max[a], position[i + a])
    }
  }
  const offset = [-(min[0] + max[0]) / 2, -min[1], -(min[2] + max[2]) / 2]
  for (let i = 0; i < position.length; i += 3) {
    for (let a = 0; a < 3; a++) position[i + a] = (position[i + a] + offset[a]) * scale
  }
  for (let i = 0; i < normal.length; i += 3) {
    const len = Math.hypot(normal[i], normal[i + 1], normal[i + 2]) || 1
    for (let a = 0; a < 3; a++) normal[i + a] /= len
  }
  for (const { indices } of primitives) {
    for (let i = 0; i < indices.length; i += 3) {
      ;[indices[i + 1], indices[i + 2]] = [indices[i + 2], indices[i + 1]]
    }
  }
  mesh.bounds = {
    min: min.map((m, a) => (m + offset[a]) * scale),
    max: max.map((m, a) => (m + offset[a]) * scale),
  }
  return mesh
}

// --- PNG -------------------------------------------------------------------
// 8-bit, non-interlaced RGB/RGBA only — what CommunityDragon serves.
function decodePng(buf) {
  let o = 8
  let width = 0
  let height = 0
  let channels = 0
  const idat = []
  while (o < buf.length) {
    const len = buf.readUInt32BE(o)
    const type = buf.toString('latin1', o + 4, o + 8)
    const data = buf.subarray(o + 8, o + 8 + len)
    if (type === 'IHDR') {
      width = data.readUInt32BE(0)
      height = data.readUInt32BE(4)
      const [depth, colorType, , , interlace] = data.subarray(8)
      channels = { 2: 3, 6: 4 }[colorType]
      if (depth !== 8 || !channels || interlace) throw new Error('unsupported PNG')
    } else if (type === 'IDAT') {
      idat.push(data)
    }
    o += 12 + len
  }
  const raw = inflateSync(Buffer.concat(idat))
  const stride = width * channels
  const px = Buffer.alloc(height * stride)
  for (let y = 0; y < height; y++) {
    const filter = raw[y * (stride + 1)]
    const line = raw.subarray(y * (stride + 1) + 1, (y + 1) * (stride + 1))
    for (let x = 0; x < stride; x++) {
      const a = x >= channels ? px[y * stride + x - channels] : 0
      const b = y > 0 ? px[(y - 1) * stride + x] : 0
      const c = x >= channels && y > 0 ? px[(y - 1) * stride + x - channels] : 0
      px[y * stride + x] = (line[x] + unfilter(filter, a, b, c)) & 0xff
    }
  }
  return { width, height, channels, px }
}

function unfilter(filter, a, b, c) {
  switch (filter) {
    case 0: return 0
    case 1: return a
    case 2: return b
    case 3: return (a + b) >> 1
    case 4: return paeth(a, b, c)
    default: throw new Error(`bad PNG filter ${filter}`)
  }
}

function paeth(a, b, c) {
  const p = a + b - c
  const pa = Math.abs(p - a)
  const pb = Math.abs(p - b)
  const pc = Math.abs(p - c)
  return pa <= pb && pa <= pc ? a : pb <= pc ? b : c
}

// Box filter down to size×size RGB. Alpha is dropped: League packs other
// data there, and the scene draws every kept submesh opaque.
function downscale({ width, height, channels, px }, size) {
  const out = Buffer.alloc(size * size * 3)
  const fx = width / size
  const fy = height / size
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const sum = [0, 0, 0]
      let n = 0
      for (let sy = Math.floor(y * fy); sy < Math.max(Math.floor((y + 1) * fy), Math.floor(y * fy) + 1); sy++) {
        for (let sx = Math.floor(x * fx); sx < Math.max(Math.floor((x + 1) * fx), Math.floor(x * fx) + 1); sx++) {
          const i = (sy * width + sx) * channels
          for (let ch = 0; ch < 3; ch++) sum[ch] += px[i + ch]
          n++
        }
      }
      for (let ch = 0; ch < 3; ch++) out[(y * size + x) * 3 + ch] = Math.round(sum[ch] / n)
    }
  }
  return out
}

// RGB PNG, filter chosen per row by the smallest sum of absolute residuals.
function encodePng(rgb, size) {
  const stride = size * 3
  const rows = []
  for (let y = 0; y < size; y++) {
    let best = null
    let bestScore = Infinity
    for (let filter = 0; filter <= 4; filter++) {
      const row = Buffer.alloc(stride + 1)
      row[0] = filter
      let score = 0
      for (let x = 0; x < stride; x++) {
        const a = x >= 3 ? rgb[y * stride + x - 3] : 0
        const b = y > 0 ? rgb[(y - 1) * stride + x] : 0
        const c = x >= 3 && y > 0 ? rgb[(y - 1) * stride + x - 3] : 0
        const v = (rgb[y * stride + x] - unfilter(filter, a, b, c)) & 0xff
        row[x + 1] = v
        score += v < 128 ? v : 256 - v
      }
      if (score < bestScore) [best, bestScore] = [row, score]
    }
    rows.push(best)
  }
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(size, 0)
  ihdr.writeUInt32BE(size, 4)
  ihdr.set([8, 2, 0, 0, 0], 8)
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    pngChunk('IHDR', ihdr),
    pngChunk('IDAT', deflateSync(Buffer.concat(rows), { level: 9 })),
    pngChunk('IEND', Buffer.alloc(0)),
  ])
}

function pngChunk(type, data) {
  const head = Buffer.alloc(8)
  head.writeUInt32BE(data.length, 0)
  head.write(type, 4, 'latin1')
  const crc = Buffer.alloc(4)
  crc.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), data])), 0)
  return Buffer.concat([head, data, crc])
}

const CRC_TABLE = Array.from({ length: 256 }, (_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c >>> 0
})

function crc32(buf) {
  let c = 0xffffffff
  for (const byte of buf) c = CRC_TABLE[(c ^ byte) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

// --- GLB -------------------------------------------------------------------
const GL = { FLOAT: 5126, UNSIGNED_SHORT: 5123, ARRAY_BUFFER: 34962, ELEMENT_ARRAY_BUFFER: 34963, NEAREST: 9728, NEAREST_MIPMAP_LINEAR: 9986 }

function buildGlb(name, mesh, pngs) {
  const views = []
  const chunks = []
  let byteOffset = 0
  const addView = (bytes, target) => {
    const padded = Buffer.alloc(Math.ceil(bytes.length / 4) * 4)
    bytes.copy(padded)
    views.push({ buffer: 0, byteOffset, byteLength: bytes.length, ...(target && { target }) })
    chunks.push(padded)
    byteOffset += padded.length
    return views.length - 1
  }
  const bytesOf = (typed) => Buffer.from(typed.buffer, typed.byteOffset, typed.byteLength)
  const vertexCount = mesh.position.length / 3

  const accessors = [
    { bufferView: addView(bytesOf(mesh.position), GL.ARRAY_BUFFER), componentType: GL.FLOAT, count: vertexCount, type: 'VEC3', min: mesh.bounds.min, max: mesh.bounds.max },
    { bufferView: addView(bytesOf(mesh.normal), GL.ARRAY_BUFFER), componentType: GL.FLOAT, count: vertexCount, type: 'VEC3' },
    { bufferView: addView(bytesOf(mesh.uv), GL.ARRAY_BUFFER), componentType: GL.FLOAT, count: vertexCount, type: 'VEC2' },
  ]
  const primitives = mesh.primitives.map(({ indices }, i) => {
    accessors.push({ bufferView: addView(bytesOf(indices), GL.ELEMENT_ARRAY_BUFFER), componentType: GL.UNSIGNED_SHORT, count: indices.length, type: 'SCALAR' })
    return { attributes: { POSITION: 0, NORMAL: 1, TEXCOORD_0: 2 }, indices: accessors.length - 1, material: i }
  })
  const json = {
    asset: { version: '2.0', generator: 'rakuzan tools/tavern/skn2glb.mjs' },
    scene: 0,
    scenes: [{ nodes: [0] }],
    nodes: [{ name, mesh: 0 }],
    meshes: [{ name, primitives }],
    materials: pngs.map((_, i) => ({ name: `${name}-${i}`, pbrMetallicRoughness: { baseColorTexture: { index: i }, metallicFactor: 0, roughnessFactor: 1 } })),
    textures: pngs.map((_, i) => ({ source: i, sampler: 0 })),
    samplers: [{ magFilter: GL.NEAREST, minFilter: GL.NEAREST_MIPMAP_LINEAR }],
    images: pngs.map((png) => ({ bufferView: addView(png), mimeType: 'image/png' })),
    accessors,
    bufferViews: views,
    buffers: [{ byteLength: byteOffset }],
  }

  let jsonBytes = Buffer.from(JSON.stringify(json))
  jsonBytes = Buffer.concat([jsonBytes, Buffer.alloc((4 - (jsonBytes.length % 4)) % 4, 0x20)])
  const bin = Buffer.concat(chunks)
  const header = Buffer.alloc(12)
  header.writeUInt32LE(0x46546c67, 0) // "glTF"
  header.writeUInt32LE(2, 4)
  header.writeUInt32LE(12 + 8 + jsonBytes.length + 8 + bin.length, 8)
  const chunkHead = (len, type) => {
    const b = Buffer.alloc(8)
    b.writeUInt32LE(len, 0)
    b.writeUInt32LE(type, 4)
    return b
  }
  return Buffer.concat([header, chunkHead(jsonBytes.length, 0x4e4f534a), jsonBytes, chunkHead(bin.length, 0x004e4942), bin])
}

// --- main ------------------------------------------------------------------
async function convert(champion) {
  const skin = await skinOf(champion)
  const mesh = toGltfSpace(pickSubmeshes(parseSkn(await download(skin.mesh)), skin.textureOf), skin.scale)
  const pngs = await Promise.all(
    mesh.primitives.map(async ({ texture }) => encodePng(downscale(decodePng(await download(texture)), TEXTURE_SIZE), TEXTURE_SIZE)),
  )
  const glb = buildGlb(champion, mesh, pngs)
  const out = join(root, 'web', 'public', 'tavern', 'models', `${champion}.glb`)
  await mkdir(dirname(out), { recursive: true })
  await writeFile(out, glb)
  const size = mesh.bounds.max.map((m, a) => (m - mesh.bounds.min[a]).toFixed(2)).join(' × ')
  const triangles = mesh.primitives.reduce((n, p) => n + p.indices.length / 3, 0)
  console.log(`${champion}: ${mesh.position.length / 3} vertices, ${triangles} triangles, ${pngs.length} textures, ${size} m, ${(glb.length / 1024).toFixed(0)} KiB`)
}

const champions = process.argv.length > 2 ? process.argv.slice(2) : CHAMPIONS
for (const champion of champions) await convert(champion)
