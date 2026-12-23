import type { ExpenseImageInference } from '@/api'
import { exponent } from '@/lib/money'

export const MAX_IMAGE_EDGE = 2000

export type FormPatch = { amount?: string; currency?: string; description?: string }

export type FilledField = 'description' | 'amount' | 'currency'

export type ScanStatus =
  | { kind: 'idle' }
  | { kind: 'reading' }
  | { kind: 'done'; fields: FilledField[] }
  | { kind: 'error'; message: string }

export const UNSUPPORTED_IMAGE_MESSAGE = 'This file is not a supported image.'

/** The first file whose type is an image, or null when there is none. */
export function imageFileFrom(files: ArrayLike<File>): File | null {
  for (let i = 0; i < files.length; i++) {
    if (files[i].type.startsWith('image/')) return files[i]
  }
  return null
}

/** The form fields that a patch fills, in form order. */
export function filledFields(patch: FormPatch): FilledField[] {
  const fields: FilledField[] = []
  if (patch.description !== undefined) fields.push('description')
  if (patch.amount !== undefined) fields.push('amount')
  if (patch.currency !== undefined) fields.push('currency')
  return fields
}

/** Joins field names for a sentence, such as "description, amount and currency". */
export function fieldsPhrase(fields: FilledField[]): string {
  if (fields.length <= 1) return fields.join('')
  return `${fields.slice(0, -1).join(', ')} and ${fields[fields.length - 1]}`
}

/** Maps an inference reply to the form fields it can fill. */
export function applyInference(
  result: ExpenseImageInference,
  currencies: string[],
  formCurrency: string,
): FormPatch {
  const patch: FormPatch = {}
  if (result.currency && currencies.includes(result.currency)) patch.currency = result.currency
  if (result.amount) {
    // The reply always has two decimals, which the form rejects for a currency that has none.
    patch.amount = exponent(patch.currency ?? formCurrency) === 0
      ? result.amount.replace(/\.00?$/, '')
      : result.amount
  }
  if (result.title) patch.description = result.title
  return patch
}

/** The message to show when reading an image fails. */
export function imageErrorMessage(err: unknown): string {
  const fallback = 'Failed to read the image'
  // A SyntaxError means that the reply was not JSON, for example a proxy's HTML error page.
  if (err instanceof SyntaxError || !(err instanceof Error)) return fallback
  return err.message || fallback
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
