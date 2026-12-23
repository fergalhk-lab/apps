// frontend/src/components/CreateGroupDialog.tsx
import { useState, useEffect } from 'react'
import { api, type UserSummary } from '@/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { badgeVariants } from '@/components/ui/badge'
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
import { cn } from '@/lib/utils'
import { X } from 'lucide-react'

interface Props {
  currentUserId: string
  onClose: () => void
  onCreated: (groupId: string) => void
}

export default function CreateGroupDialog({ currentUserId, onClose, onCreated }: Props) {
  const [name, setName] = useState('')
  const [currency, setCurrency] = useState('GBP')
  const [currencies, setCurrencies] = useState<string[]>([])
  const [availableUsers, setAvailableUsers] = useState<UserSummary[]>([])
  const [selectedMembers, setSelectedMembers] = useState<UserSummary[]>([])
  const [error, setError] = useState('')

  useEffect(() => {
    api.getUsers()
      .then(res => setAvailableUsers((res.users ?? []).filter(u => u.id !== currentUserId)))
      .catch(err => setError(err instanceof Error ? err.message : 'Failed to load users'))
  }, [currentUserId])

  useEffect(() => {
    api.getCurrencies()
      .then(res => setCurrencies(Object.keys(res.rates).sort()))
      .catch(() => {/* silently fall back to typed input */})
  }, [])

  function toggleMember(user: UserSummary) {
    setSelectedMembers(prev =>
      prev.some(m => m.id === user.id)
        ? prev.filter(m => m.id !== user.id)
        : [...prev, user]
    )
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    if (selectedMembers.length === 0) {
      setError('Add at least one other member')
      return
    }
    try {
      const group = await api.createGroup(name, currency, selectedMembers.map(u => u.id))
      onCreated(group.id)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create group')
    }
  }

  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Create group</DialogTitle>
          <DialogDescription className="sr-only">
            Choose a name, a currency and the members of the new group.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit} className="contents">
          <DialogBody className="space-y-4">
            <div className="space-y-2">
              <Label>Group name</Label>
              <Input
                placeholder="Weekend trip"
                value={name}
                onChange={e => setName(e.target.value)}
                required
              />
            </div>
            <div className="space-y-2">
              <Label>Currency</Label>
              {currencies.length > 0 ? (
                <Select value={currency} onValueChange={setCurrency}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {currencies.map(c => (
                      <SelectItem key={c} value={c}>{c}</SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              ) : (
                <Input
                  placeholder="GBP"
                  value={currency}
                  onChange={e => setCurrency(e.target.value)}
                  required
                />
              )}
            </div>
            <div className="space-y-2">
              <Label>Members</Label>
              {/* Selected members chips */}
              <div className="min-h-10 border rounded-md p-2 flex flex-wrap gap-1">
                {selectedMembers.length === 0 && (
                  <span className="text-xs text-muted-foreground italic self-center">
                    Click below to add members…
                  </span>
                )}
                {selectedMembers.map(u => (
                  <button
                    key={u.id}
                    type="button"
                    onClick={() => toggleMember(u)}
                    aria-label={`Remove ${u.username}`}
                    className={cn(
                      badgeVariants({ variant: 'secondary' }),
                      'max-w-full gap-2 min-h-6 coarse:min-h-11 coarse:min-w-11 hover:text-destructive',
                    )}
                  >
                    <span className="truncate">{u.username}</span>
                    <X className="h-3 w-3 shrink-0" />
                  </button>
                ))}
              </div>
              {/* Available users list */}
              <div className="max-h-36 overflow-y-auto border rounded-md divide-y">
                {availableUsers.map(u => {
                  const selected = selectedMembers.some(m => m.id === u.id)
                  return (
                    <button
                      key={u.id}
                      type="button"
                      onClick={() => toggleMember(u)}
                      className={`w-full flex items-center gap-2 px-3 py-2 text-sm text-left transition-colors coarse:min-h-11 ${
                        selected ? 'bg-primary/10 text-primary' : 'hover:bg-muted'
                      }`}
                    >
                      <span className="w-4 text-center">{selected ? '✓' : ''}</span>
                      {u.username}
                    </button>
                  )
                })}
                {availableUsers.length === 0 && !error && (
                  <p className="text-xs text-muted-foreground p-3">No other users found.</p>
                )}
              </div>
            </div>
          </DialogBody>
          {error && <p className="text-sm text-destructive">{error}</p>}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>Cancel</Button>
            <Button type="submit">Create</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
