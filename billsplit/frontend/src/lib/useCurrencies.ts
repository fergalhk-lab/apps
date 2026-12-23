import { useEffect, useState } from 'react'
import { api } from '@/api'

let loading: Promise<string[]> | null = null

/** Loads the sorted currency codes once. A failed load is not kept, so the next call tries again. */
export function loadCurrencies(): Promise<string[]> {
  if (loading) return loading
  loading = api.getCurrencies()
    .then(res => Object.keys(res.rates).sort())
    .catch(err => {
      loading = null
      throw err
    })
  return loading
}

/** The sorted currency codes. The list is empty until the load completes, and stays empty if it fails. */
export function useCurrencies(): string[] {
  const [currencies, setCurrencies] = useState<string[]>([])

  useEffect(() => {
    loadCurrencies().then(setCurrencies).catch(() => {})
  }, [])

  return currencies
}
