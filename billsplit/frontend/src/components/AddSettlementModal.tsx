// frontend/src/components/AddSettlementModal.tsx
import { useId, useState } from 'react'
import { api, errorMessage, type Group } from '@/api'
import { exponent, formatAmount, parseMoney, type Money } from '@/lib/money'
import { Button } from '@/components/ui/button'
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
import MemberSelect from '@/components/MemberSelect'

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
  const [pending, setPending] = useState(false)
  const id = useId()

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (pending) return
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
    setPending(true)
    try {
      await api.addSettlement(group.id, { from, to, amount: money })
      onSaved()
    } catch (err) {
      setError(errorMessage(err, 'Failed to record settlement'))
    } finally {
      setPending(false)
    }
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
              <MemberSelect id={`${id}-from`} value={from} onChange={setFrom} members={group.members} />
            </div>
            <div className="space-y-2">
              <Label htmlFor={`${id}-to`}>To</Label>
              <MemberSelect id={`${id}-to`} value={to} onChange={setTo} members={group.members} />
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
          {error && <p role="alert" className="text-sm text-negative">{error}</p>}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>Cancel</Button>
            <Button type="submit" pending={pending}>Record</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
