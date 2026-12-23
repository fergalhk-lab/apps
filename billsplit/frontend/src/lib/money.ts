/** An amount in the minor units of an ISO 4217 currency, e.g. pence for GBP. */
export type Money = { amount: number; currency: string }

// ISO 4217 currencies that do not have two decimal places. Matches the Go money package.
const ZERO_DECIMALS = new Set([
  'BIF', 'CLP', 'DJF', 'GNF', 'ISK', 'JPY', 'KMF', 'KRW', 'PYG',
  'RWF', 'UGX', 'UYI', 'VND', 'VUV', 'XAF', 'XOF', 'XPF',
])
const THREE_DECIMALS = new Set(['BHD', 'IQD', 'JOD', 'KWD', 'LYD', 'OMR', 'TND'])

export function exponent(currency: string): number {
  if (ZERO_DECIMALS.has(currency)) return 0
  if (THREE_DECIMALS.has(currency)) return 3
  return 2
}

/**
 * Parses an unsigned decimal string. Returns null if the text is not a number,
 * has more decimals than the currency permits, or is too large to hold exactly.
 */
export function parseMoney(text: string, currency: string): Money | null {
  const match = /^(\d*)(?:\.(\d*))?$/.exec(text.trim())
  if (!match) return null
  const [, whole, fraction = ''] = match
  const places = exponent(currency)
  if (whole + fraction === '' || fraction.length > places) return null

  const amount = Number(whole) * 10 ** places + Number(fraction.padEnd(places, '0'))
  return Number.isSafeInteger(amount) ? { amount, currency } : null
}

export function formatAmount({ amount, currency }: Money): string {
  const places = exponent(currency)
  const scale = 10 ** places
  const sign = amount < 0 ? '-' : ''
  const abs = Math.abs(amount)
  const whole = `${sign}${Math.floor(abs / scale)}`
  return places === 0 ? whole : `${whole}.${String(abs % scale).padStart(places, '0')}`
}

export function formatMoney(m: Money): string {
  return `${m.currency} ${formatAmount(m)}`
}

export function formatSigned(m: Money): string {
  return `${m.amount >= 0 ? '+' : ''}${formatAmount(m)}`
}

/** The text colour class of a signed balance. Zero counts as positive, as in `formatSigned`. */
export function balanceClass(m: Money): string {
  return m.amount >= 0 ? 'text-positive' : 'text-negative'
}

/**
 * Splits the integer `total` in proportion to `weights` using the largest
 * remainder method. Must give the same result as the Go money package.
 */
export function allocate(total: number, weights: number[]): number[] {
  const sum = weights.reduce((a, b) => a + b, 0)
  const raw = weights.map(w => (total * w) / sum)
  const parts = raw.map(Math.floor)
  // Quantised so that float noise does not decide which equal remainder wins.
  const keys = raw.map((r, i) => Math.round((r - parts[i]) * 1e6))

  const leftover = total - parts.reduce((a, b) => a + b, 0)
  const order = weights.map((_, i) => i).sort((a, b) => keys[b] - keys[a] || a - b)
  for (let k = 0; k < leftover; k++) {
    parts[order[k]] += 1
  }
  return parts
}
