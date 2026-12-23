import { describe, expect, it } from 'vitest'
import { isMember, memberName } from './members'

const members = [{ id: 'u1', username: 'alice' }, { id: 'u2', username: 'bob' }]

describe('memberName', () => {
  it('returns the username of a member', () => {
    expect(memberName(members, 'u2')).toBe('bob')
  })
  it('returns the id when no member has it', () => {
    expect(memberName(members, 'u9')).toBe('u9')
  })
})

describe('isMember', () => {
  it('is true for a user in the list', () => {
    expect(isMember(members, 'u1')).toBe(true)
  })
  it('is false for a user who is not in the list', () => {
    expect(isMember(members, 'u9')).toBe(false)
  })
  it('is false for an empty list', () => {
    expect(isMember([], 'u1')).toBe(false)
  })
})
