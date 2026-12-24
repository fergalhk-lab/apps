import { describe, it, expect } from 'vitest'
import { adminCell, permissionCell } from './permissions'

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
  const user = (isAdmin: boolean, invite: boolean, manageFX = false) => ({ isAdmin, permissions: { invite, manageFX } })
  it('shows the stored permission for a non-admin', () => {
    expect(permissionCell(user(false, true), 'invite', false)).toEqual({ checked: true, disabled: false })
    expect(permissionCell(user(false, false), 'invite', false)).toEqual({ checked: false, disabled: false })
  })
  it('reads each permission from its own key', () => {
    const u = user(false, false, true)
    expect(permissionCell(u, 'manageFX', false)).toEqual({ checked: true, disabled: false })
    expect(permissionCell(u, 'invite', false)).toEqual({ checked: false, disabled: false })
  })
  it('is checked and disabled for an admin', () =>
    expect(permissionCell(user(true, false), 'invite', false)).toEqual({ checked: true, disabled: true }))
  it('is disabled while a request is pending', () =>
    expect(permissionCell(user(false, true), 'invite', true)).toEqual({ checked: true, disabled: true }))
})
