export function formatUtcTime(iso: string | null): string {
  if (iso === null) return 'unknown'
  // toISOString is always UTC: 'YYYY-MM-DDTHH:mm:ss.sssZ'.
  return `${new Date(iso).toISOString().slice(0, 16).replace('T', ' ')} UTC`
}

export function sortedRates(rates: Record<string, number>): [string, number][] {
  return Object.entries(rates).sort(([a], [b]) => a.localeCompare(b))
}
