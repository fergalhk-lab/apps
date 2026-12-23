export function formatUtcTime(iso: string | null): string {
  if (iso === null) return 'unknown'
  const date = new Date(iso)
  // toISOString throws for an invalid date, and a throw in render unmounts the app.
  if (Number.isNaN(date.getTime())) return 'unknown'
  // toISOString is always UTC: 'YYYY-MM-DDTHH:mm:ss.sssZ'.
  return `${date.toISOString().slice(0, 16).replace('T', ' ')} UTC`
}

export function sortedRates(rates: Record<string, number>): [string, number][] {
  return Object.entries(rates).sort(([a], [b]) => a.localeCompare(b))
}
