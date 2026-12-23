import { describe, expect, it } from 'vitest'
import { formatUtcTime, sortedRates } from './fxAdmin'

describe('formatUtcTime', () => {
  it('is "unknown" for null', () => expect(formatUtcTime(null)).toBe('unknown'))
  it('is "unknown" for a date that does not parse', () =>
    expect(formatUtcTime('not a date')).toBe('unknown'))
  it('formats in UTC to the minute', () =>
    expect(formatUtcTime('2026-12-23T06:00:45Z')).toBe('2026-12-23 06:00 UTC'))
  it('converts an offset time to UTC', () =>
    expect(formatUtcTime('2026-12-23T01:30:00+02:00')).toBe('2026-12-22 23:30 UTC'))
})

describe('sortedRates', () => {
  it('sorts by currency code', () =>
    expect(sortedRates({ USD: 1, AUD: 1.5, EUR: 0.9 })).toEqual([['AUD', 1.5], ['EUR', 0.9], ['USD', 1]]))
  it('is empty for no rates', () => expect(sortedRates({})).toEqual([]))
})
