import { ApiError } from '../api'

// A team's image as the admin panel frames and sends it (docs/league_rules.md,
// Team images; design-manual → Team logo): the side in pixels, the files it
// takes, and the most it zooms in, in percent.
export const SIDE = 256
export const LOGO_TYPES = ['image/png', 'image/jpeg', 'image/webp']
export const MAX_ZOOM = 300

// A frame to draw into: the logo's square by default, the card image's 4:3.
export interface Frame {
  width: number
  height: number
}
const SQUARE: Frame = { width: SIDE, height: SIDE }
// The card image's frame (PlayerImageEditor): 4:3, the mini card's art shape.
export const IMAGE_FRAME: Frame = { width: 640, height: 480 }

const refused = () => new ApiError('invalid_image')

// The scale at 100%: the file covers the frame (its centered crop fills it).
const coverScale = (bitmap: ImageBitmap, frame: Frame) => Math.max(frame.width / bitmap.width, frame.height / bitmap.height)

// The least zoom, in percent: the whole file inside the frame. Rounded up,
// so the long side loses at most 1% rather than leave a hairline gap.
export const fitZoom = (bitmap: ImageBitmap, frame: Frame = SQUARE) =>
  Math.ceil((100 * Math.min(frame.width / bitmap.width, frame.height / bitmap.height)) / coverScale(bitmap, frame))

// Decodes a picked file; a file that is no image the browser reads is
// refused like one the server would (invalid_image), and never leaves it.
export async function decodeLogo(file: File): Promise<ImageBitmap> {
  if (!LOGO_TYPES.includes(file.type)) throw refused()
  return createImageBitmap(file).catch(() => {
    throw refused()
  })
}

// Draws the team image on a SIDE × SIDE canvas (Zoom): at 100% the file's
// centered square fills it, above that its center is magnified, below it the
// file shrinks toward whole, the rest left transparent for the team color.
// Where the crop sits when the scaled image overflows the frame: -1 shows
// its left/top edge, 0 its center, 1 its right/bottom edge (the user,
// 2026-12-06: "deixa recortar a foto e posicionar direito"). An axis the
// image does not overflow ignores its offset.
export interface Offset {
  x: number
  y: number
}
export const CENTER: Offset = { x: 0, y: 0 }

// How far the scaled image overflows the frame on each axis, in pixels.
export function slack(bitmap: ImageBitmap, zoom: number, frame: Frame = SQUARE): Offset {
  const scale = (coverScale(bitmap, frame) * zoom) / 100
  return { x: Math.max(0, bitmap.width * scale - frame.width), y: Math.max(0, bitmap.height * scale - frame.height) }
}

export function drawLogo(canvas: HTMLCanvasElement, bitmap: ImageBitmap, zoom: number, frame: Frame = SQUARE, offset: Offset = CENTER) {
  const context = canvas.getContext('2d')
  if (!context) throw refused()
  const scale = (coverScale(bitmap, frame) * zoom) / 100
  const [width, height] = [bitmap.width * scale, bitmap.height * scale]
  const over = slack(bitmap, zoom, frame)
  context.clearRect(0, 0, frame.width, frame.height)
  context.imageSmoothingQuality = 'high'
  context.drawImage(
    bitmap,
    (frame.width - width) / 2 - (offset.x * over.x) / 2,
    (frame.height - height) / 2 - (offset.y * over.y) / 2,
    width,
    height,
  )
}

// The image as the panel sends it: what the preview shows, as a PNG.
export async function logoPng(bitmap: ImageBitmap, zoom: number, frame: Frame = SQUARE, offset: Offset = CENTER): Promise<Blob> {
  const canvas = document.createElement('canvas')
  canvas.width = frame.width
  canvas.height = frame.height
  drawLogo(canvas, bitmap, zoom, frame, offset)
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'))
  if (!blob) throw refused()
  return blob
}
