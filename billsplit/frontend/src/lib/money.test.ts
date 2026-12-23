import { describe, it, expect } from 'vitest'
import { allocate, balanceClass, exponent, formatAmount, formatMoney, formatSigned, parseMoney } from './money'

describe('exponent', () => {
  it('uses the ISO table', () => {
    expect(exponent('JPY')).toBe(0)
    expect(exponent('KWD')).toBe(3)
    expect(exponent('GBP')).toBe(2)
  })
})

describe('parseMoney', () => {
  it('parses to minor units without float error', () => {
    expect(parseMoney('19.99', 'GBP')).toEqual({ amount: 1999, currency: 'GBP' })
    expect(parseMoney('0.07', 'GBP')).toEqual({ amount: 7, currency: 'GBP' })
    expect(parseMoney('12', 'GBP')).toEqual({ amount: 1200, currency: 'GBP' })
    expect(parseMoney('12.5', 'GBP')).toEqual({ amount: 1250, currency: 'GBP' })
    expect(parseMoney(' 12.50 ', 'GBP')).toEqual({ amount: 1250, currency: 'GBP' })
    expect(parseMoney('.5', 'GBP')).toEqual({ amount: 50, currency: 'GBP' })
    expect(parseMoney('1500', 'JPY')).toEqual({ amount: 1500, currency: 'JPY' })
    expect(parseMoney('1.234', 'KWD')).toEqual({ amount: 1234, currency: 'KWD' })
  })

  it('rejects input it cannot represent exactly', () => {
    const cases = [
      ['10.999', 'GBP'], ['10.5', 'JPY'], ['', 'GBP'], ['.', 'GBP'], ['abc', 'GBP'],
      ['-5', 'GBP'], ['1e3', 'GBP'], ['1,50', 'GBP'], ['90071992547409.93', 'GBP'],
    ]
    for (const [text, currency] of cases) expect(parseMoney(text, currency)).toBeNull()
  })
})

describe('format', () => {
  it('formats with the currency decimals', () => {
    expect(formatAmount({ amount: 1250, currency: 'GBP' })).toBe('12.50')
    expect(formatAmount({ amount: -5, currency: 'GBP' })).toBe('-0.05')
    expect(formatAmount({ amount: 1500, currency: 'JPY' })).toBe('1500')
    expect(formatAmount({ amount: 1234, currency: 'KWD' })).toBe('1.234')
    expect(formatMoney({ amount: 1250, currency: 'GBP' })).toBe('GBP 12.50')
    expect(formatSigned({ amount: 1250, currency: 'GBP' })).toBe('+12.50')
    expect(formatSigned({ amount: 0, currency: 'GBP' })).toBe('+0.00')
    expect(formatSigned({ amount: -5, currency: 'GBP' })).toBe('-0.05')
  })
})

describe('balanceClass', () => {
  it('colours zero as positive, like the sign of formatSigned', () => {
    expect(balanceClass({ amount: 1250, currency: 'GBP' })).toBe('text-positive')
    expect(balanceClass({ amount: 0, currency: 'GBP' })).toBe('text-positive')
    expect(balanceClass({ amount: -5, currency: 'GBP' })).toBe('text-negative')
  })
})

describe('allocate', () => {
  it('matches the Go allocation', () => {
    expect(allocate(100, [1, 1, 1])).toEqual([34, 33, 33])
    expect(allocate(9001, [5001, 5000])).toEqual([4501, 4500])
    expect(allocate(100, [1, 0])).toEqual([100, 0])
    expect(allocate(2, [4, 1, 1])).toEqual([2, 0, 0])
  })
})
