import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'

const ok = { ok: true, status: 200, json: () => Promise.resolve({ rates: { USD: 1.2, EUR: 1.1, GBP: 1 } }) }

describe('loadCurrencies', () => {
  let loadCurrencies: () => Promise<string[]>

  // Each test imports a new copy of the module, so the stored request does not carry over.
  beforeEach(async () => {
    vi.resetModules()
    ;({ loadCurrencies } = await import('./useCurrencies'))
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('returns the sorted codes and requests them once', async () => {
    const fetchMock = vi.fn().mockResolvedValue(ok)
    vi.stubGlobal('fetch', fetchMock)

    expect(await loadCurrencies()).toEqual(['EUR', 'GBP', 'USD'])
    expect(await loadCurrencies()).toEqual(['EUR', 'GBP', 'USD'])
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('requests the codes again after a failed load', async () => {
    const fetchMock = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValue(ok)
    vi.stubGlobal('fetch', fetchMock)

    await expect(loadCurrencies()).rejects.toThrow('offline')
    expect(await loadCurrencies()).toEqual(['EUR', 'GBP', 'USD'])
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
})
