import type { Member } from '@/api'

/** Returns the username of the member with the given ID, or the ID if no member has it. */
export function memberName(members: Member[], id: string): string {
  return members.find(m => m.id === id)?.username ?? id
}
