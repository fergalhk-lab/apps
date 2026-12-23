import { useState, useEffect } from 'react'
import { api, type FXAdminResponse } from '@/api'
import { formatUtcTime, sortedRates } from '@/lib/fxAdmin'
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

interface Props {
  onClose: () => void
}

export default function FXAdminDialog({ onClose }: Props) {
  const [fx, setFX] = useState<FXAdminResponse | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    api.getFXAdmin()
      .then(setFX)
      .catch(err => setError(err instanceof Error ? err.message : 'Failed to load FX rates'))
  }, [])

  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>FX admin</DialogTitle>
          <DialogDescription className="sr-only">
            View the exchange rates and the last sync time.
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-4">
          {fx && (
            <>
              <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
                <dt className="text-muted-foreground">Last sync</dt>
                <dd>{formatUtcTime(fx.syncedAt)}</dd>
                <dt className="text-muted-foreground">Provider updated</dt>
                <dd>{formatUtcTime(fx.providerUpdatedAt)}</dd>
                <dt className="text-muted-foreground">Base</dt>
                <dd>{fx.base}</dd>
              </dl>
              <div className="max-h-72 overflow-y-auto border rounded-md">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="border-b">
                      <th className="px-3 py-1 text-left font-medium">Currency</th>
                      <th className="px-3 py-1 text-right font-medium">Rate</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y">
                    {sortedRates(fx.rates).map(([code, rate]) => (
                      <tr key={code}>
                        <td className="px-3 py-1">{code}</td>
                        <td className="px-3 py-1 text-right tabular-nums">{rate}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
          {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
        </DialogBody>
      </DialogContent>
    </Dialog>
  )
}
