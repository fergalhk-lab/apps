import { type Permissions, type UserSummary } from '@/api'

export type CellState = { checked: boolean; disabled: boolean }

// The permission columns of the users table, in display order.
export const PERMISSION_COLUMNS: readonly { key: keyof Permissions; header: string }[] = [
  { key: 'invite', header: 'Can invite' },
  { key: 'manageFX', header: 'Can manage FX' },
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
