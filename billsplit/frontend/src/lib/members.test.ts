import { describe, expect, it } from 'vitest'
import { memberName } from './members'

const members = [{ id: 'u1', username: 'alice' }, { id: 'u2', username: 'bob' }]

describe('memberName', () => {
  it('returns the username of a member', () => {
    expect(memberName(members, 'u2')).toBe('bob')
  })
  it('returns the id when no member has it', () => {
    expect(memberName(members, 'u9')).toBe('u9')
  })
})
