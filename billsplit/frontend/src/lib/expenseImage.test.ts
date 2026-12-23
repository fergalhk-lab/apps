import { describe, it, expect } from 'vitest'
import { applyInference, fieldsPhrase, filledFields, imageErrorMessage, imageFileFrom, scaledSize } from './expenseImage'

describe('applyInference', () => {
  it('returns all fields', () =>
    expect(applyInference({ amount: '4.50', currency: 'GBP', title: 'Coffee' }, ['EUR', 'GBP'], 'EUR'))
      .toEqual({ amount: '4.50', currency: 'GBP', description: 'Coffee' }))

  it('omits a currency that the list does not offer', () =>
    expect(applyInference({ amount: '4.50', currency: 'JPY' }, ['EUR', 'GBP'], 'GBP')).toEqual({ amount: '4.50' }))

  it('omits absent fields', () =>
    expect(applyInference({ amount: '4.50' }, ['GBP'], 'GBP')).toEqual({ amount: '4.50' }))

  it('drops a zero fraction for a reply currency without decimals', () =>
    expect(applyInference({ amount: '500.00', currency: 'JPY' }, ['GBP', 'JPY'], 'GBP'))
      .toEqual({ amount: '500', currency: 'JPY' }))

  it('uses the form currency when the reply has none', () =>
    expect(applyInference({ amount: '500.00' }, ['GBP', 'JPY'], 'JPY')).toEqual({ amount: '500' }))

  it('drops a single zero decimal', () =>
    expect(applyInference({ amount: '500.0' }, ['JPY'], 'JPY')).toEqual({ amount: '500' }))

  it('keeps the fraction when the reply currency is not offered', () =>
    expect(applyInference({ amount: '500.00', currency: 'JPY' }, ['GBP'], 'GBP')).toEqual({ amount: '500.00' }))

  it('does not round a non-zero fraction', () =>
    expect(applyInference({ amount: '500.50' }, ['JPY'], 'JPY')).toEqual({ amount: '500.50' }))

  it('keeps the decimals of a two-decimal currency', () =>
    expect(applyInference({ amount: '4.50' }, ['GBP'], 'GBP')).toEqual({ amount: '4.50' }))
})

describe('imageErrorMessage', () => {
  it('hides a JSON parse error', () =>
    expect(imageErrorMessage(new SyntaxError('Unexpected token <'))).toBe('Failed to read the image'))

  it('shows the message of an error', () =>
    expect(imageErrorMessage(new Error('image is too large'))).toBe('image is too large'))

  it('handles a value that is not an error', () =>
    expect(imageErrorMessage('boom')).toBe('Failed to read the image'))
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

const file = (name: string, type: string) => new File(['x'], name, { type })

describe('imageFileFrom', () => {
  it('returns the first image file', () => {
    const png = file('a.png', 'image/png')
    expect(imageFileFrom([file('a.pdf', 'application/pdf'), png, file('b.jpg', 'image/jpeg')])).toBe(png)
  })

  it('returns null when no file is an image', () =>
    expect(imageFileFrom([file('a.pdf', 'application/pdf'), file('b', '')])).toBeNull())

  it('returns null for an empty list', () => expect(imageFileFrom([])).toBeNull())
})

describe('filledFields', () => {
  it('lists the fields in the order description, amount, currency', () =>
    expect(filledFields({ currency: 'GBP', amount: '4.50', description: 'Coffee' }))
      .toEqual(['description', 'amount', 'currency']))

  it('omits fields that the patch does not have', () =>
    expect(filledFields({ amount: '4.50' })).toEqual(['amount']))

  it('returns an empty list for an empty patch', () => expect(filledFields({})).toEqual([]))
})

describe('fieldsPhrase', () => {
  it('names one field', () => expect(fieldsPhrase(['amount'])).toBe('amount'))

  it('joins two fields with "and"', () =>
    expect(fieldsPhrase(['description', 'amount'])).toBe('description and amount'))

  it('joins three fields with a comma and "and"', () =>
    expect(fieldsPhrase(['description', 'amount', 'currency'])).toBe('description, amount and currency'))
})
