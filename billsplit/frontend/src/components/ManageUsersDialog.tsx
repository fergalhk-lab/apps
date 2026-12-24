import { useState, useEffect } from 'react'
import { toast } from 'sonner'
import { api, errorMessage, type Permissions, type UserSummary } from '@/api'
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { adminCell, PERMISSION_COLUMNS, permissionCell, type CellState } from '@/lib/permissions'

interface Props {
  currentUserId: string
  onClose: () => void
}

// The label fills the cell, so the touch target is larger than the checkbox.
function CheckboxCell({ label, state, onChange }: {
  label: string
  state: CellState
  onChange: (checked: boolean) => void
}) {
  return (
    <td className="px-3 py-1">
      <label className="flex items-center justify-center min-h-8 coarse:min-h-11">
        <input
          type="checkbox"
          aria-label={label}
          checked={state.checked}
          disabled={state.disabled}
          onChange={e => onChange(e.target.checked)}
        />
      </label>
    </td>
  )
}

export default function ManageUsersDialog({ currentUserId, onClose }: Props) {
  const [users, setUsers] = useState<UserSummary[]>([])
  const [pendingIds, setPendingIds] = useState<string[]>([])
  const [error, setError] = useState('')

  useEffect(() => {
    api.getUsers()
      .then(res => setUsers(res.users ?? []))
      .catch(err => setError(errorMessage(err, 'Failed to load users')))
  }, [])

  // The row changes only after the server confirms, so a failure keeps the stored value.
  async function setPermission(user: UserSummary, key: keyof Permissions, value: boolean) {
    setPendingIds(prev => [...prev, user.id])
    try {
      const permissions = await api.setUserPermissions(user.id, { ...user.permissions, [key]: value })
      setUsers(prev => prev.map(u => (u.id === user.id ? { ...u, permissions } : u)))
    } catch (err) {
      toast.error(errorMessage(err, 'Failed to update permissions'))
    } finally {
      setPendingIds(prev => prev.filter(id => id !== user.id))
    }
  }

  async function setAdmin(user: UserSummary, isAdmin: boolean) {
    setPendingIds(prev => [...prev, user.id])
    try {
      const res = await api.setUserAdmin(user.id, isAdmin)
      setUsers(prev => prev.map(u => (u.id === user.id ? { ...u, isAdmin: res.isAdmin } : u)))
    } catch (err) {
      toast.error(errorMessage(err, 'Failed to update admin role'))
    } finally {
      setPendingIds(prev => prev.filter(id => id !== user.id))
    }
  }

  return (
    <Dialog open onOpenChange={open => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Users</DialogTitle>
          <DialogDescription className="sr-only">
            Set which users are admins and what each user can do.
          </DialogDescription>
        </DialogHeader>
        {/* The dialog body scrolls, so the table has no height limit of its own. */}
        <DialogBody className="space-y-4">
          {users.length > 0 && (
            <div className="border rounded-md">
              <table className="w-full text-sm">
                <thead className="border-b text-xs">
                  <tr>
                    <th scope="col" className="px-3 py-2 text-left font-medium">User</th>
                    <th scope="col" className="px-3 py-2 text-center font-medium whitespace-nowrap">Admin</th>
                    {PERMISSION_COLUMNS.map(col => (
                      <th key={col.key} scope="col" className="px-3 py-2 text-center font-medium sm:whitespace-nowrap">
                        {col.header}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {users.map(u => {
                    const pending = pendingIds.includes(u.id)
                    return (
                      <tr key={u.id}>
                        {/* w-full with max-w-0 lets a long username truncate in a table cell. */}
                        <td className="w-full max-w-0 px-3 py-1">
                          <span className="flex items-center gap-1">
                            <span className="truncate">{u.username}</span>
                            {u.id === currentUserId && (
                              <span className="flex-shrink-0 text-muted-foreground">(you)</span>
                            )}
                          </span>
                        </td>
                        <CheckboxCell
                          label={`Admin: ${u.username}`}
                          state={adminCell(u, currentUserId, pending)}
                          onChange={isAdmin => setAdmin(u, isAdmin)}
                        />
                        {PERMISSION_COLUMNS.map(col => (
                          <CheckboxCell
                            key={col.key}
                            label={`${col.header}: ${u.username}`}
                            state={permissionCell(u, col.key, pending)}
                            onChange={value => setPermission(u, col.key, value)}
                          />
                        ))}
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}
          {error && <p role="alert" className="text-sm text-negative">{error}</p>}
        </DialogBody>
      </DialogContent>
    </Dialog>
  )
}
