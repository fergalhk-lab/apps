// frontend/src/components/AddExpenseModal.tsx
import { useState, useEffect, useRef, useId } from 'react'
import { api, type Group } from '@/api'
import { allocate, exponent, formatAmount, parseMoney, type Money } from '@/lib/money'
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
import ScanReceiptCard from '@/components/ScanReceiptCard'
import {
  applyInference,
  fileToJpegBase64,
  filledFields,
  imageErrorMessage,
  UNSUPPORTED_IMAGE_MESSAGE,
  type ScanStatus,
} from '@/lib/expenseImage'

type SplitMode = 'equal' | 'shares' | 'fixed' | 'percentage' | 'single'

// Exported for testing
export function computeSplits(
  mode: SplitMode,
  total: Money | null,
  members: string[],
  shares: Record<string, string>,
  fixed: Record<string, string>,
  percentages: Record<string, string>,
  owedBy = '',
): Record<string, Money> | null {
  if (!total || total.amount <= 0) return null
  const { currency } = total

  const toSplits = (amounts: number[]) =>
    Object.fromEntries(members.map((m, i) => [m, { amount: amounts[i], currency }]))

  if (mode === 'equal') {
    return toSplits(allocate(total.amount, members.map(() => 1)))
  }

  if (mode === 'shares') {
    const nums = members.map(m => parseFloat(shares[m]) || 0)
    if (nums.reduce((a, b) => a + b, 0) === 0) return null
    return toSplits(allocate(total.amount, nums))
  }

  if (mode === 'percentage') {
    const pcts = members.map(m => parseFloat(percentages[m]) || 0)
    const pctSum = pcts.reduce((a, b) => a + b, 0)
    if (Math.abs(pctSum - 100) > 0.01) return null
    return toSplits(allocate(total.amount, pcts))
  }

  if (mode === 'single') {
    if (!members.includes(owedBy)) return null
    return toSplits(members.map(m => m === owedBy ? total.amount : 0))
  }

  // An empty field is zero; a field that cannot be parsed invalidates the split.
  const amounts = members.map(m => fixed[m].trim() ? parseMoney(fixed[m], currency)?.amount : 0)
  return amounts.every(a => a !== undefined) ? toSplits(amounts) : null
}

// Exported for testing
export function defaultOwedBy(members: string[], paidBy: string): string {
  return members.find(m => m !== paidBy) ?? members[0] ?? ''
}

interface Props {
  group: Group
  currentUserId: string
  onClose: () => void
  onSaved: () => void
  onDuplicate: () => void
}

export default function AddExpenseModal({ group, currentUserId, onClose, onSaved, onDuplicate }: Props) {
  const memberIds = group.members.map(m => m.id)
  const [description, setDescription] = useState('')
  const [amount, setAmount] = useState('')
  const [currency, setCurrency] = useState(group.currency)
  const [currencies, setCurrencies] = useState<string[]>([])
  const [paidBy, setPaidBy] = useState(
    memberIds.includes(currentUserId) ? currentUserId : (memberIds[0] ?? '')
  )
  const [owedBy, setOwedBy] = useState(() => defaultOwedBy(memberIds, paidBy))
  const [splitMode, setSplitMode] = useState<SplitMode>('equal')
  const [shares, setShares] = useState<Record<string, string>>(
    () => Object.fromEntries(memberIds.map(id => [id, '1']))
  )
  const [fixed, setFixed] = useState<Record<string, string>>(
    () => Object.fromEntries(memberIds.map(id => [id, '0']))
  )
  const [percentages, setPercentages] = useState<Record<string, string>>(
    () => Object.fromEntries(memberIds.map(id => [id, (100 / memberIds.length).toFixed(2)]))
  )
  const [error, setError] = useState('')
  const [pending, run] = usePending()
  const formId = useId()
  const [scanStatus, setScanStatus] = useState<ScanStatus>({ kind: 'idle' })
  const mounted = useRef(true)
  // The user can change the currency while an image is read.
  const currencyRef = useRef(currency)

  useEffect(() => {
    currencyRef.current = currency
  }, [currency])

  useEffect(() => {
    mounted.current = true
    return () => { mounted.current = false }
  }, [])

  // A file dropped outside the scan card would make the browser open it and discard the form.
  useEffect(() => {
    const blockFileDrop = (e: DragEvent) => {
      if (e.dataTransfer?.types.includes('Files')) e.preventDefault()
    }
    window.addEventListener('dragover', blockFileDrop)
    window.addEventListener('drop', blockFileDrop)
    return () => {
      window.removeEventListener('dragover', blockFileDrop)
      window.removeEventListener('drop', blockFileDrop)
    }
  }, [])

  useEffect(() => {
    api.getCurrencies()
      .then(res => setCurrencies(Object.keys(res.rates).sort()))
      .catch(() => {/* silently fall back to group currency only */})
  }, [])

  const total = parseMoney(amount, currency)
  const splits = computeSplits(splitMode, total, memberIds, shares, fixed, percentages, owedBy)
  const splitsTotal = {
    amount: Object.values(splits ?? {}).reduce((a, b) => a + b.amount, 0),
    currency,
  }
  const splitsMismatch = splitMode === 'fixed' && total && splits && splitsTotal.amount !== total.amount
  const percentageSum = splitMode === 'percentage'
    ? memberIds.reduce((acc, id) => acc + (parseFloat(percentages[id]) || 0), 0)
    : 100
  const percentageMismatch = splitMode === 'percentage' && amount && Math.abs(percentageSum - 100) > 0.01

  async function inferFromImage(file: File) {
    setScanStatus({ kind: 'reading' })
    try {
      let image: string
      try {
        image = await fileToJpegBase64(file)
      } catch {
        if (mounted.current) setScanStatus({ kind: 'error', message: UNSUPPORTED_IMAGE_MESSAGE })
        return
      }
      if (!mounted.current) return

      const result = await api.inferExpenseImage(image)
      if (!mounted.current) return
      if (result.userError) {
        setScanStatus({ kind: 'error', message: result.userError })
        return
      }
      const patch = applyInference(
        result,
        currencies.length > 0 ? currencies : [group.currency],
        currencyRef.current,
      )
      if (patch.amount !== undefined) setAmount(patch.amount)
      if (patch.currency !== undefined) setCurrency(patch.currency)
      if (patch.description !== undefined) setDescription(patch.description)
      const fields = filledFields(patch)
      if (fields.length === 0) {
        setScanStatus({ kind: 'error', message: 'Could not read an amount from this image. Enter the expense manually.' })
      } else {
        setScanStatus({ kind: 'done', fields })
      }
    } catch (err) {
      if (mounted.current) setScanStatus({ kind: 'error', message: imageErrorMessage(err) })
    }
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    const invalidFixed = splitMode === 'fixed' &&
      memberIds.some(id => fixed[id].trim() && !parseMoney(fixed[id], currency))
    if ((amount && !total) || invalidFixed) {
      setError(`Enter an amount with at most ${exponent(currency)} decimal places`)
      return
    }
    if (total?.amount === 0) {
      setError('Amount must be greater than 0')
      return
    }
    if (percentageMismatch) {
      setError(`Percentages sum to ${percentageSum.toFixed(2)}% but must equal 100%`)
      return
    }
    if (!total || !splits) { setError('Invalid split configuration'); return }
    if (splitsMismatch) {
      setError(`Splits sum to ${formatAmount(splitsTotal)} but total is ${formatAmount(total)}`)
      return
    }
    await run(async () => {
      try {
        await api.addExpense(group.id, { description, amount: total, paidBy, splits })
        onSaved()
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to add expense')
        if (err instanceof Error && 'status' in err && err.status === 429) onDuplicate()
      }
    })
  }

  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Add expense</DialogTitle>
          <DialogDescription className="sr-only">
            Scan a receipt or enter the details of a shared expense.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit} className="contents">
          <DialogBody className="space-y-4">
            <ScanReceiptCard
              status={scanStatus}
              onFile={file => void inferFromImage(file)}
              onUnsupported={() => setScanStatus({ kind: 'error', message: UNSUPPORTED_IMAGE_MESSAGE })}
            />
            <div className="flex items-center gap-2 text-xs uppercase tracking-wide text-muted-foreground">
              <div className="h-px flex-1 bg-border" />
              or enter the details
              <div className="h-px flex-1 bg-border" />
            </div>
            <div className="space-y-2">
              <Label htmlFor={`${formId}-description`}>Description</Label>
              <Input
                id={`${formId}-description`}
                placeholder="Description"
                value={description}
                onChange={e => setDescription(e.target.value)}
                required
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor={`${formId}-amount`}>Amount</Label>
              <div className="flex gap-2">
                <Input
                  id={`${formId}-amount`}
                  type="number"
                  inputMode="decimal"
                  step="any"
                  min="0"
                  placeholder="0.00"
                  value={amount}
                  onChange={e => setAmount(e.target.value)}
                  required
                />
                <Select value={currency} onValueChange={setCurrency}>
                  <SelectTrigger className="w-28" aria-label="Currency">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {(currencies.length > 0 ? currencies : [group.currency]).map(c => (
                      <SelectItem key={c} value={c}>{c}</SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>
            <div className="space-y-2">
              <Label htmlFor={`${formId}-paid-by`}>Paid by</Label>
              <Select value={paidBy} onValueChange={setPaidBy}>
                <SelectTrigger id={`${formId}-paid-by`}><SelectValue /></SelectTrigger>
                <SelectContent>
                  {group.members.map(m => <SelectItem key={m.id} value={m.id}>{m.username}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label htmlFor={`${formId}-split`}>Split</Label>
              <Select value={splitMode} onValueChange={v => setSplitMode(v as SplitMode)}>
                <SelectTrigger id={`${formId}-split`}><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="equal">Equal split</SelectItem>
                  <SelectItem value="shares">By shares</SelectItem>
                  <SelectItem value="percentage">By percentage</SelectItem>
                  <SelectItem value="fixed">Fixed amounts</SelectItem>
                  <SelectItem value="single">One person</SelectItem>
                </SelectContent>
              </Select>
            </div>

            {splitMode === 'single' && (
              <div className="space-y-2">
                <Label htmlFor={`${formId}-owed-by`}>Owed by</Label>
                <Select value={owedBy} onValueChange={setOwedBy}>
                  <SelectTrigger id={`${formId}-owed-by`}><SelectValue /></SelectTrigger>
                  <SelectContent>
                    {group.members.map(m => <SelectItem key={m.id} value={m.id}>{m.username}</SelectItem>)}
                  </SelectContent>
                </Select>
              </div>
            )}

            {splitMode === 'shares' && (
              <div role="group" aria-label="Shares" className="space-y-2">
                {group.members.map(m => (
                  <div key={m.id} className="flex items-center gap-3">
                    <Label htmlFor={`${formId}-member-${m.id}`} className="w-24 truncate">{m.username}</Label>
                    <Input
                      id={`${formId}-member-${m.id}`}
                      type="number"
                      step="0.1"
                      min="0"
                      className="w-24"
                      value={shares[m.id]}
                      onChange={e => setShares({ ...shares, [m.id]: e.target.value })}
                    />
                  </div>
                ))}
              </div>
            )}

            {splitMode === 'percentage' && (
              <div role="group" aria-label="Percentages" className="space-y-2">
                {group.members.map(m => (
                  <div key={m.id} className="flex items-center gap-3">
                    <Label htmlFor={`${formId}-member-${m.id}`} className="w-24 truncate">{m.username}</Label>
                    <div className="flex items-center gap-1">
                      <Input
                        id={`${formId}-member-${m.id}`}
                        type="number"
                        step="0.01"
                        min="0"
                        max="100"
                        className="w-24"
                        value={percentages[m.id]}
                        onChange={e => setPercentages({ ...percentages, [m.id]: e.target.value })}
                      />
                      <span className="text-sm text-muted-foreground">%</span>
                    </div>
                  </div>
                ))}
                {amount && (
                  <p className={`text-xs ${percentageMismatch ? 'text-negative' : 'text-positive'}`}>
                    Total: {percentageSum.toFixed(2)}% of 100%
                  </p>
                )}
              </div>
            )}

            {splitMode === 'fixed' && (
              <div role="group" aria-label="Fixed amounts" className="space-y-2">
                {group.members.map(m => (
                  <div key={m.id} className="flex items-center gap-3">
                    <Label htmlFor={`${formId}-member-${m.id}`} className="w-24 truncate">{m.username}</Label>
                    <Input
                      id={`${formId}-member-${m.id}`}
                      type="number"
                      inputMode="decimal"
                      step="any"
                      min="0"
                      className="w-24"
                      value={fixed[m.id]}
                      onChange={e => setFixed({ ...fixed, [m.id]: e.target.value })}
                    />
                  </div>
                ))}
                {total && (
                  <p className={`text-xs ${splitsMismatch ? 'text-negative' : 'text-positive'}`}>
                    Splits total: {formatAmount(splitsTotal)} / {formatAmount(total)}
                  </p>
                )}
              </div>
            )}
          </DialogBody>
          <FormError message={error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>Cancel</Button>
            <Button type="submit" pending={pending}>Add</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
