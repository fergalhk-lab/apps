import { describe, it, expect } from 'vitest'
import { canInvite } from './permissions'

describe('canInvite', () => {
  it('is true for an admin without the stored permission', () =>
    expect(canInvite({ isAdmin: true, permissions: { invite: false } })).toBe(true))
  it('is true for a non-admin with the permission', () =>
    expect(canInvite({ isAdmin: false, permissions: { invite: true } })).toBe(true))
  it('is false for a non-admin without the permission', () =>
    expect(canInvite({ isAdmin: false, permissions: { invite: false } })).toBe(false))
  it('is false before /me loads', () => expect(canInvite(null)).toBe(false))
})
