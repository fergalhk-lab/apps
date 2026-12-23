import { type Me } from '@/api'

// Admins can always invite. me is null until /me loads.
export function canInvite(me: Pick<Me, 'isAdmin' | 'permissions'> | null): boolean {
  return me !== null && (me.isAdmin || me.permissions.invite)
}
