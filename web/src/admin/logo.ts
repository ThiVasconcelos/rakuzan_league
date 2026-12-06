import { ApiError } from '../api'

// A team's image as the admin panel frames and sends it (docs/league_rules.md,
// Team images; design-manual → Team logo): the side in pixels, the files it
// takes, and the most it zooms in, in percent.
export const SIDE = 256
export const LOGO_TYPES = ['image/png', 'image/jpeg', 'image/webp']
export const MAX_ZOOM = 300

const refused = () => new ApiError('invalid_image')

// The least zoom, in percent: the whole file inside the square. Rounded up,
// so the long side loses at most 1% rather than leave a hairline gap.
export const fitZoom = (bitmap: ImageBitmap) =>
  Math.ceil((100 * Math.min(bitmap.width, bitmap.height)) / Math.max(bitmap.width, bitmap.height))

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
export function drawLogo(canvas: HTMLCanvasElement, bitmap: ImageBitmap, zoom: number) {
  const context = canvas.getContext('2d')
  if (!context) throw refused()
  const scale = (SIDE * zoom) / 100 / Math.min(bitmap.width, bitmap.height)
  const [width, height] = [bitmap.width * scale, bitmap.height * scale]
  context.clearRect(0, 0, SIDE, SIDE)
  context.imageSmoothingQuality = 'high'
  context.drawImage(bitmap, (SIDE - width) / 2, (SIDE - height) / 2, width, height)
}

// The team image as the panel sends it: what the preview shows, as a PNG.
export async function logoPng(bitmap: ImageBitmap, zoom: number): Promise<Blob> {
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = SIDE
  drawLogo(canvas, bitmap, zoom)
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'))
  if (!blob) throw refused()
  return blob
}
