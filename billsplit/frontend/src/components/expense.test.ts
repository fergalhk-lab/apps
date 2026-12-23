import { describe, it, expect } from 'vitest'
import { computeSplits, defaultOwedBy } from './AddExpenseModal'

const gbp = (amount: number) => ({ amount, currency: 'GBP' })

describe('computeSplits', () => {
  const members = ['Alice', 'Bob', 'Carol']

  it('splits equally', () => {
    const result = computeSplits('equal', gbp(9000), members, {}, {}, {})
    expect(result).toEqual({ Alice: gbp(3000), Bob: gbp(3000), Carol: gbp(3000) })
  })

  it('splits by shares', () => {
    const shares = { Alice: '2', Bob: '1', Carol: '1' }
    const result = computeSplits('shares', gbp(10000), members, shares, {}, {})
    expect(result).toEqual({ Alice: gbp(5000), Bob: gbp(2500), Carol: gbp(2500) })
  })

  it('splits by fixed amounts', () => {
    const fixed = { Alice: '50', Bob: '30.5', Carol: '19.50' }
    const result = computeSplits('fixed', gbp(10000), members, {}, fixed, {})
    expect(result).toEqual({ Alice: gbp(5000), Bob: gbp(3050), Carol: gbp(1950) })
  })

  it('fixed: uses zero for an empty field', () => {
    const fixed = { Alice: '100', Bob: '', Carol: '  ' }
    const result = computeSplits('fixed', gbp(10000), members, {}, fixed, {})
    expect(result).toEqual({ Alice: gbp(10000), Bob: gbp(0), Carol: gbp(0) })
  })

  it('fixed: returns null for a non-empty field it cannot represent', () => {
    const fixed = (invalid: string) => ({ Alice: '100', Bob: '', Carol: invalid })
    expect(computeSplits('fixed', gbp(10000), members, {}, fixed('0.001'), {})).toBeNull()
    const jpy = { amount: 100, currency: 'JPY' }
    expect(computeSplits('fixed', jpy, members, {}, fixed('0.5'), {})).toBeNull()
  })

  it('returns null for zero shares sum', () => {
    const shares = { Alice: '0', Bob: '0', Carol: '0' }
    expect(computeSplits('shares', gbp(10000), members, shares, {}, {})).toBeNull()
  })

  it('equal split: sums exactly to total when not evenly divisible', () => {
    const result = computeSplits('equal', gbp(10000), members, {}, {}, {})
    expect(result).toEqual({ Alice: gbp(3334), Bob: gbp(3333), Carol: gbp(3333) })
  })

  it('shares: sums exactly to total when rounding would lose a penny', () => {
    const shares = { Alice: '1', Bob: '1', Carol: '1' }
    const result = computeSplits('shares', gbp(1000), members, shares, {}, {})
    expect(result).toEqual({ Alice: gbp(334), Bob: gbp(333), Carol: gbp(333) })
  })

  it('splits in the currency of the total', () => {
    const jpy = (amount: number) => ({ amount, currency: 'JPY' })
    const result = computeSplits('equal', jpy(1000), members, {}, {}, {})
    expect(result).toEqual({ Alice: jpy(334), Bob: jpy(333), Carol: jpy(333) })
  })

  it('splits by percentage', () => {
    const pcts = { Alice: '50', Bob: '30', Carol: '20' }
    const result = computeSplits('percentage', gbp(10000), members, {}, {}, pcts)
    expect(result).toEqual({ Alice: gbp(5000), Bob: gbp(3000), Carol: gbp(2000) })
  })

  it('percentage: sums exactly to total when percentages cause rounding', () => {
    const pcts = { Alice: '33.33', Bob: '33.33', Carol: '33.34' }
    const result = computeSplits('percentage', gbp(1000), members, {}, {}, pcts)
    expect(result).toEqual({ Alice: gbp(333), Bob: gbp(333), Carol: gbp(334) })
  })

  it('percentage: returns null when percentages do not sum to 100', () => {
    const pcts = { Alice: '40', Bob: '40', Carol: '10' }
    expect(computeSplits('percentage', gbp(10000), members, {}, {}, pcts)).toBeNull()
  })

  it('returns null without a total', () => {
    expect(computeSplits('equal', null, members, {}, {}, {})).toBeNull()
  })

  it('returns null when total is zero', () => {
    expect(computeSplits('equal', gbp(0), members, {}, {}, {})).toBeNull()
  })

  it('single: gives the full amount to the selected member', () => {
    const result = computeSplits('single', gbp(10001), members, {}, {}, {}, 'Bob')
    expect(result).toEqual({ Alice: gbp(0), Bob: gbp(10001), Carol: gbp(0) })
  })

  it('single: uses the currency of the total', () => {
    const jpy = (amount: number) => ({ amount, currency: 'JPY' })
    const result = computeSplits('single', jpy(1000), members, {}, {}, {}, 'Carol')
    expect(result).toEqual({ Alice: jpy(0), Bob: jpy(0), Carol: jpy(1000) })
  })

  it('single: returns null when the selected member is not in the member list', () => {
    expect(computeSplits('single', gbp(10000), members, {}, {}, {}, 'Dave')).toBeNull()
    expect(computeSplits('single', gbp(10000), members, {}, {}, {})).toBeNull()
    expect(computeSplits('single', gbp(10000), [], {}, {}, {}, '')).toBeNull()
  })
})

describe('defaultOwedBy', () => {
  it('returns the first member who is not the payer', () => {
    expect(defaultOwedBy(['Alice', 'Bob', 'Carol'], 'Alice')).toBe('Bob')
    expect(defaultOwedBy(['Alice', 'Bob', 'Carol'], 'Bob')).toBe('Alice')
  })

  it('returns the only member of a group with one member', () => {
    expect(defaultOwedBy(['Alice'], 'Alice')).toBe('Alice')
  })

  it('returns an empty string for a group with no members', () => {
    expect(defaultOwedBy([], '')).toBe('')
  })
})
