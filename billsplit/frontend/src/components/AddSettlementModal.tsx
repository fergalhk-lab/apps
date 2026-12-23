// frontend/src/components/AddSettlementModal.tsx
import { useId, useState } from 'react'
import { api, type Group } from '@/api'
import { exponent, formatAmount, parseMoney, type Money } from '@/lib/money'
import { usePending } from '@/lib/usePending'
import { Button } from '@/components/ui/button'
import { FormError } from '@/components/ui/form-error'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

interface Props {
  group: Group
  onClose: () => void
  onSaved: () => void
  initialFrom?: string
  initialTo?: string
  initialAmount?: Money
}

export default function AddSettlementModal({ group, onClose, onSaved, initialFrom, initialTo, initialAmount }: Props) {
  const [from, setFrom] = useState(initialFrom ?? group.members[0]?.id ?? '')
  const [to, setTo] = useState(initialTo ?? group.members[1]?.id ?? group.members[0]?.id ?? '')
  const [amount, setAmount] = useState(initialAmount ? formatAmount(initialAmount) : '')
  const [error, setError] = useState('')
  const [pending, run] = usePending()
  const id = useId()

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    if (from === to) {
      setError('Cannot settle with yourself')
      return
    }
    const money = parseMoney(amount, group.currency)
    if (!money) {
      setError(`Enter an amount with at most ${exponent(group.currency)} decimal places`)
      return
    }
    if (money.amount === 0) {
      setError('Amount must be greater than 0')
      return
    }
    await run(async () => {
      try {
        await api.addSettlement(group.id, { from, to, amount: money })
        onSaved()
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to record settlement')
      }
    })
  }

  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Record settlement</DialogTitle>
          <DialogDescription className="sr-only">
            Record a payment from one group member to another.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit} className="contents">
          <DialogBody className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor={`${id}-from`}>From</Label>
              <Select value={from} onValueChange={setFrom}>
                <SelectTrigger id={`${id}-from`}><SelectValue /></SelectTrigger>
                <SelectContent>
                  {group.members.map(m => <SelectItem key={m.id} value={m.id}>{m.username}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label htmlFor={`${id}-to`}>To</Label>
              <Select value={to} onValueChange={setTo}>
                <SelectTrigger id={`${id}-to`}><SelectValue /></SelectTrigger>
                <SelectContent>
                  {group.members.map(m => <SelectItem key={m.id} value={m.id}>{m.username}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label htmlFor={`${id}-amount`}>Amount ({group.currency})</Label>
              <Input
                id={`${id}-amount`}
                type="number"
                inputMode="decimal"
                step="any"
                min="0"
                placeholder="0.00"
                value={amount}
                onChange={e => setAmount(e.target.value)}
                required
              />
            </div>
          </DialogBody>
          <FormError message={error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>Cancel</Button>
            <Button type="submit" pending={pending}>Record</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
