import { useState, useEffect } from 'react'
import { toast } from 'sonner'
import { api, type UserSummary } from '@/api'
import { Badge } from '@/components/ui/badge'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

interface Props {
  onClose: () => void
}

export default function ManageUsersDialog({ onClose }: Props) {
  const [users, setUsers] = useState<UserSummary[]>([])
  const [pendingIds, setPendingIds] = useState<string[]>([])
  const [error, setError] = useState('')

  useEffect(() => {
    api.getUsers()
      .then(res => setUsers(res.users ?? []))
      .catch(err => setError(err instanceof Error ? err.message : 'Failed to load users'))
  }, [])

  // The row changes only after the server confirms, so a failure keeps the stored value.
  async function setInvite(user: UserSummary, invite: boolean) {
    setPendingIds(prev => [...prev, user.id])
    try {
      const permissions = await api.setUserPermissions(user.id, { ...user.permissions, invite })
      setUsers(prev => prev.map(u => (u.id === user.id ? { ...u, permissions } : u)))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to update permissions')
    } finally {
      setPendingIds(prev => prev.filter(id => id !== user.id))
    }
  }

  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Users</DialogTitle>
        </DialogHeader>
        {users.length > 0 && (
          <ul className="max-h-72 overflow-y-auto border rounded-md divide-y">
            {users.map(u => (
              <li key={u.id} className="flex items-center justify-between gap-2 px-3 py-2 text-sm">
                <span className="flex items-center gap-2 min-w-0">
                  <span className="truncate">{u.username}</span>
                  {u.isAdmin && <Badge variant="secondary">Admin</Badge>}
                </span>
                <label className="flex flex-shrink-0 items-center gap-2 text-xs">
                  <input
                    type="checkbox"
                    aria-label={`Can invite: ${u.username}`}
                    checked={u.isAdmin || u.permissions.invite}
                    disabled={u.isAdmin || pendingIds.includes(u.id)}
                    onChange={e => setInvite(u, e.target.checked)}
                  />
                  Can invite
                </label>
              </li>
            ))}
          </ul>
        )}
        {error && <p className="text-sm text-destructive">{error}</p>}
      </DialogContent>
    </Dialog>
  )
}
