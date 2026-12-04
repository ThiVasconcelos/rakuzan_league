import * as THREE from 'three'

// The pixel-art look (docs/tavern.md): the scene renders into a small HDR
// target, then one full-screen pass tone-maps it, draws depth outlines,
// dithers, snaps every pixel to the scene's palette and dissolves to black
// for transitions. The canvas stays at that small size and CSS upscales it
// with nearest-neighbor at an integer scale.

// Rows of the low-resolution frame, about; width follows the viewport.
const FRAME_ROWS = 216
// Palette entries the shader holds; setLook refuses a longer palette.
const MAX_COLORS = 64

export interface Look {
  palette: readonly string[]
  // Outline color, also the color of the dissolve.
  ink: string
  exposure: number
  // Darkening at the corners, 0 to 1.
  vignette: number
}

const vertexShader = /* glsl */ `
  varying vec2 vUv;
  void main() {
    vUv = uv;
    gl_Position = vec4(position.xy, 0.0, 1.0);
  }
`

const fragmentShader = /* glsl */ `
  #include <packing>
  uniform sampler2D tColor;
  uniform sampler2D tDepth;
  uniform vec2 texel;
  uniform float near;
  uniform float far;
  uniform float exposure;
  uniform float vignette;
  uniform vec3 ink;
  uniform float fade;
  uniform vec3 paletteLab[${MAX_COLORS}];
  uniform vec3 paletteRgb[${MAX_COLORS}];
  uniform int paletteSize;
  varying vec2 vUv;

  float viewDepth(vec2 uv) {
    return -perspectiveDepthToViewZ(texture2D(tDepth, uv).r, near, far);
  }

  // 4×4 ordered (Bayer) threshold in [0, 1).
  float bayer(vec2 p) {
    ivec2 i = ivec2(mod(p, 4.0));
    int m[16] = int[16](0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5);
    return float(m[i.y * 4 + i.x]) / 16.0;
  }

  // Narkowicz's ACES fit.
  vec3 tonemap(vec3 x) {
    return clamp((x * (2.51 * x + 0.03)) / (x * (2.43 * x + 0.59) + 0.14), 0.0, 1.0);
  }

  vec3 toSrgb(vec3 c) {
    return mix(c * 12.92, 1.055 * pow(c, vec3(1.0 / 2.4)) - 0.055, step(0.0031308, c));
  }

  vec3 toLinear(vec3 c) {
    return mix(c / 12.92, pow((c + 0.055) / 1.055, vec3(2.4)), step(0.04045, c));
  }

  vec3 oklab(vec3 c) {
    vec3 lms = mat3(
      0.4122214708, 0.2119034982, 0.0883024619,
      0.5363325363, 0.6806995451, 0.2817188376,
      0.0514459929, 0.1073969566, 0.6299787005
    ) * c;
    lms = pow(max(lms, 0.0), vec3(1.0 / 3.0));
    return mat3(
      0.2104542553, 1.9779984951, 0.0259040371,
      0.7936177850, -2.4285922050, 0.7827717662,
      -0.0040720468, 0.4505937099, -0.8086757660
    ) * lms;
  }

  void main() {
    vec3 hdr = texture2D(tColor, vUv).rgb * exposure;
    vec3 color = toSrgb(tonemap(hdr));

    // Outline the near side of every depth step, except light sources.
    float d = viewDepth(vUv);
    float neighbor = max(
      max(viewDepth(vUv - vec2(texel.x, 0.0)), viewDepth(vUv + vec2(texel.x, 0.0))),
      max(viewDepth(vUv - vec2(0.0, texel.y)), viewDepth(vUv + vec2(0.0, texel.y)))
    );
    float edge = step(0.12 * d + 0.05, neighbor - d);
    edge *= 1.0 - smoothstep(0.55, 0.9, max(color.r, max(color.g, color.b)));
    color = mix(color, ink, edge * 0.8);

    vec2 corner = vUv - 0.5;
    color *= 1.0 - vignette * dot(corner, corner) * 2.0;

    float threshold = bayer(gl_FragCoord.xy);
    color += (threshold - 0.5) * 0.07;

    vec3 lab = oklab(toLinear(clamp(color, 0.0, 1.0)));
    float best = 1e9;
    vec3 snapped = ink;
    for (int i = 0; i < ${MAX_COLORS}; i++) {
      if (i >= paletteSize) break;
      vec3 delta = lab - paletteLab[i];
      float dist = dot(delta, delta);
      if (dist < best) {
        best = dist;
        snapped = paletteRgb[i];
      }
    }

    // Dithered dissolve: pixels drop out in Bayer order.
    gl_FragColor = vec4(threshold < fade ? ink : snapped, 1.0);
  }
`

// sRGB hex → OKLab, the space the shader compares colors in.
function toOklab(color: THREE.Color): THREE.Vector3 {
  const c = color.clone().convertSRGBToLinear()
  const l = Math.cbrt(0.4122214708 * c.r + 0.5363325363 * c.g + 0.0514459929 * c.b)
  const m = Math.cbrt(0.2119034982 * c.r + 0.6806995451 * c.g + 0.1073969566 * c.b)
  const s = Math.cbrt(0.0883024619 * c.r + 0.2817188376 * c.g + 0.6299787005 * c.b)
  return new THREE.Vector3(
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  )
}

export class PixelRenderer {
  readonly renderer: THREE.WebGLRenderer
  private readonly target: THREE.WebGLRenderTarget
  private readonly post: THREE.Mesh<THREE.PlaneGeometry, THREE.ShaderMaterial>
  private readonly postCamera = new THREE.OrthographicCamera()
  private readonly onSize: Array<(width: number, height: number) => void> = []
  private readonly canvas: HTMLCanvasElement
  width = 1
  height = 1

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas
    this.renderer = new THREE.WebGLRenderer({ canvas, antialias: false, powerPreference: 'high-performance' })
    this.renderer.setPixelRatio(1)
    this.target = new THREE.WebGLRenderTarget(1, 1, {
      type: THREE.HalfFloatType,
      depthTexture: new THREE.DepthTexture(1, 1),
      minFilter: THREE.NearestFilter,
      magFilter: THREE.NearestFilter,
    })
    this.post = new THREE.Mesh(
      new THREE.PlaneGeometry(2, 2),
      new THREE.ShaderMaterial({
        vertexShader,
        fragmentShader,
        depthTest: false,
        depthWrite: false,
        uniforms: {
          tColor: { value: this.target.texture },
          tDepth: { value: this.target.depthTexture },
          texel: { value: new THREE.Vector2() },
          near: { value: 0.1 },
          far: { value: 100 },
          exposure: { value: 1 },
          vignette: { value: 0 },
          ink: { value: new THREE.Color() },
          fade: { value: 0 },
          paletteLab: { value: Array.from({ length: MAX_COLORS }, () => new THREE.Vector3()) },
          paletteRgb: { value: Array.from({ length: MAX_COLORS }, () => new THREE.Color()) },
          paletteSize: { value: 0 },
        },
      }),
    )
  }

  // 0 shows the frame, 1 is fully dissolved to the ink color.
  set fade(value: number) {
    this.post.material.uniforms.fade.value = value
  }

  setLook(look: Look) {
    if (look.palette.length > MAX_COLORS) {
      throw new Error(`tavern palette has ${look.palette.length} colors; the shader holds ${MAX_COLORS}`)
    }
    const u = this.post.material.uniforms
    // Kept as raw sRGB: the shader writes straight to the canvas.
    const srgb = (hex: string) => new THREE.Color().setStyle(hex, THREE.LinearSRGBColorSpace)
    look.palette.forEach((hex, i) => {
      u.paletteRgb.value[i] = srgb(hex)
      u.paletteLab.value[i] = toOklab(srgb(hex))
    })
    u.paletteSize.value = look.palette.length
    u.ink.value = srgb(look.ink)
    u.exposure.value = look.exposure
    u.vignette.value = look.vignette
  }

  // Called with the frame size in pixels now and after every resize.
  observeSize(callback: (width: number, height: number) => void) {
    this.onSize.push(callback)
    callback(this.width, this.height)
  }

  // Fills the parent with whole device pixels per frame pixel.
  resize() {
    const parent = this.canvas.parentElement
    if (!parent) return
    const dpr = window.devicePixelRatio || 1
    const deviceWidth = parent.clientWidth * dpr
    const deviceHeight = parent.clientHeight * dpr
    const scale = Math.max(1, Math.round(deviceHeight / FRAME_ROWS))
    this.width = Math.max(1, Math.ceil(deviceWidth / scale))
    this.height = Math.max(1, Math.ceil(deviceHeight / scale))
    this.renderer.setSize(this.width, this.height, false)
    this.canvas.style.width = `${(this.width * scale) / dpr}px`
    this.canvas.style.height = `${(this.height * scale) / dpr}px`
    this.target.setSize(this.width, this.height)
    this.post.material.uniforms.texel.value.set(1 / this.width, 1 / this.height)
    for (const callback of this.onSize) callback(this.width, this.height)
  }

  // Builds the scene's shaders ahead of its first frame. Bound to the
  // target as render() draws, or three builds variants render() never uses.
  compile(scene: THREE.Scene, camera: THREE.PerspectiveCamera) {
    this.renderer.setRenderTarget(this.target)
    this.renderer.compile(scene, camera)
    this.renderer.setRenderTarget(null)
  }

  render(scene: THREE.Scene, camera: THREE.PerspectiveCamera) {
    const u = this.post.material.uniforms
    u.near.value = camera.near
    u.far.value = camera.far
    this.renderer.setRenderTarget(this.target)
    this.renderer.render(scene, camera)
    this.renderer.setRenderTarget(null)
    this.renderer.render(this.post, this.postCamera)
  }

  dispose() {
    this.target.depthTexture?.dispose()
    this.target.dispose()
    this.post.geometry.dispose()
    this.post.material.dispose()
    this.renderer.dispose()
    // Browsers cap live contexts; give this one back now, not at GC.
    this.renderer.forceContextLoss()
  }
}
