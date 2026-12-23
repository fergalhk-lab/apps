import { describe, it, expect } from 'vitest'
import { adminCell, canInvite, PERMISSION_COLUMNS, permissionCell } from './permissions'

describe('canInvite', () => {
  it('is true for an admin without the stored permission', () =>
    expect(canInvite({ isAdmin: true, permissions: { invite: false } })).toBe(true))
  it('is true for a non-admin with the permission', () =>
    expect(canInvite({ isAdmin: false, permissions: { invite: true } })).toBe(true))
  it('is false for a non-admin without the permission', () =>
    expect(canInvite({ isAdmin: false, permissions: { invite: false } })).toBe(false))
  it('is false before /me loads', () => expect(canInvite(null)).toBe(false))
})

describe('adminCell', () => {
  const bob = { id: 'b', isAdmin: false }
  const alice = { id: 'a', isAdmin: true }
  it('shows the stored role', () => {
    expect(adminCell(bob, 'a', false)).toEqual({ checked: false, disabled: false })
    expect(adminCell(alice, 'x', false)).toEqual({ checked: true, disabled: false })
  })
  it('is disabled on the row of the current user', () =>
    expect(adminCell(alice, 'a', false)).toEqual({ checked: true, disabled: true }))
  it('is disabled while a request is pending', () =>
    expect(adminCell(bob, 'a', true)).toEqual({ checked: false, disabled: true }))
  it('disables no row when the current user is unknown', () =>
    expect(adminCell(alice, null, false)).toEqual({ checked: true, disabled: false }))
})

describe('permissionCell', () => {
  const user = (isAdmin: boolean, invite: boolean) => ({ isAdmin, permissions: { invite } })
  it('shows the stored permission for a non-admin', () => {
    expect(permissionCell(user(false, true), 'invite', false)).toEqual({ checked: true, disabled: false })
    expect(permissionCell(user(false, false), 'invite', false)).toEqual({ checked: false, disabled: false })
  })
  it('is checked and disabled for an admin', () =>
    expect(permissionCell(user(true, false), 'invite', false)).toEqual({ checked: true, disabled: true }))
  it('is disabled while a request is pending', () =>
    expect(permissionCell(user(false, true), 'invite', true)).toEqual({ checked: true, disabled: true }))
})

describe('PERMISSION_COLUMNS', () => {
  it('has the invite column', () =>
    expect(PERMISSION_COLUMNS).toEqual([{ key: 'invite', header: 'Can invite' }]))
})
