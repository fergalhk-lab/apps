import { type Me, type Permissions, type UserSummary } from '@/api'

// Admins can always invite. me is null until /me loads.
export function canInvite(me: Pick<Me, 'isAdmin' | 'permissions'> | null): boolean {
  return me !== null && (me.isAdmin || me.permissions.invite)
}

export type CellState = { checked: boolean; disabled: boolean }

// The permission columns of the users table, in display order.
export const PERMISSION_COLUMNS: readonly { key: keyof Permissions; header: string }[] = [
  { key: 'invite', header: 'Can invite' },
]

// Users cannot change their own admin role. currentUserId is null if unknown.
export function adminCell(
  user: Pick<UserSummary, 'id' | 'isAdmin'>,
  currentUserId: string | null,
  pending: boolean,
): CellState {
  return { checked: user.isAdmin, disabled: pending || user.id === currentUserId }
}

// Admins have every permission, so their boxes are checked and locked.
export function permissionCell(
  user: Pick<UserSummary, 'isAdmin' | 'permissions'>,
  key: keyof Permissions,
  pending: boolean,
): CellState {
  return { checked: user.isAdmin || user.permissions[key], disabled: pending || user.isAdmin }
}
