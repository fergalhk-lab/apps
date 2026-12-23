import type { ExpenseImageInference } from '@/api'

export const MAX_IMAGE_EDGE = 2000

export type FormPatch = { amount?: string; currency?: string; description?: string }

/** Maps an inference reply to the form fields it can fill. */
export function applyInference(result: ExpenseImageInference, currencies: string[]): FormPatch {
  const patch: FormPatch = {}
  if (result.amount) patch.amount = result.amount
  if (result.currency && currencies.includes(result.currency)) patch.currency = result.currency
  if (result.title) patch.description = result.title
  return patch
}

/** Shrinks the dimensions so neither edge exceeds `maxEdge`, keeping the aspect ratio. */
export function scaledSize(width: number, height: number, maxEdge: number): { width: number; height: number } {
  const scale = Math.min(1, maxEdge / Math.max(width, height))
  return { width: Math.round(width * scale), height: Math.round(height * scale) }
}

/** Re-encodes an image file as a downscaled JPEG and returns its base64 data. */
export async function fileToJpegBase64(file: File): Promise<string> {
  const bitmap = await createImageBitmap(file)
  try {
    const { width, height } = scaledSize(bitmap.width, bitmap.height, MAX_IMAGE_EDGE)
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const context = canvas.getContext('2d')
    if (!context) throw new Error('Canvas is not available')
    // JPEG has no alpha channel, so transparent areas would otherwise turn black.
    context.fillStyle = '#fff'
    context.fillRect(0, 0, width, height)
    context.drawImage(bitmap, 0, 0, width, height)
    const dataUrl = canvas.toDataURL('image/jpeg', 0.85)
    return dataUrl.slice(dataUrl.indexOf(',') + 1)
  } finally {
    bitmap.close()
  }
}
