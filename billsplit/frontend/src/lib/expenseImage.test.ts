import { describe, it, expect } from 'vitest'
import { applyInference, scaledSize } from './expenseImage'

describe('applyInference', () => {
  it('returns all fields', () =>
    expect(applyInference({ amount: '4.50', currency: 'GBP', title: 'Coffee' }, ['EUR', 'GBP']))
      .toEqual({ amount: '4.50', currency: 'GBP', description: 'Coffee' }))

  it('omits a currency that the list does not offer', () =>
    expect(applyInference({ amount: '4.50', currency: 'JPY' }, ['EUR', 'GBP'])).toEqual({ amount: '4.50' }))

  it('omits absent fields', () =>
    expect(applyInference({ amount: '4.50' }, ['GBP'])).toEqual({ amount: '4.50' }))
})

describe('scaledSize', () => {
  it('keeps a small image', () =>
    expect(scaledSize(800, 600, 2000)).toEqual({ width: 800, height: 600 }))

  it('scales a wide image', () =>
    expect(scaledSize(4000, 3000, 2000)).toEqual({ width: 2000, height: 1500 }))

  it('scales a tall image', () =>
    expect(scaledSize(3000, 4000, 2000)).toEqual({ width: 1500, height: 2000 }))

  it('rounds to whole pixels', () =>
    expect(scaledSize(4001, 3000, 2000)).toEqual({ width: 2000, height: 1500 }))
})
