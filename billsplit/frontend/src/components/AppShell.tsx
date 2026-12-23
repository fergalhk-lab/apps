// frontend/src/components/AppShell.tsx
import { useEffect, useState } from 'react'
import { Outlet, useMatch, useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { api, getIdentity, type Group, type Me } from '@/api'
import { disableGoogleAutoSelect } from '@/lib/googleIdentity'
import { canInvite } from '@/lib/permissions'
import Sidebar from '@/components/Sidebar'
import CreateGroupDialog from '@/components/CreateGroupDialog'
import ManageUsersDialog from '@/components/ManageUsersDialog'

export type ShellContext = {
  reloadGroups: () => void
  userId: string
  favouriteGroupId: string
  preferencesLoaded: boolean
}

export default function AppShell() {
  const [groups, setGroups] = useState<Group[]>([])
  const [me, setMe] = useState<Me | null>(null)
  const [favouriteGroupId, setFavouriteGroupId] = useState('')
  const [preferencesLoaded, setPreferencesLoaded] = useState(false)
  const [showCreateGroup, setShowCreateGroup] = useState(false)
  const [showManageUsers, setShowManageUsers] = useState(false)
  const [showInvitePanel, setShowInvitePanel] = useState(false)
  const [inviteCode, setInviteCode] = useState('')
  const [collapsed, setCollapsed] = useState(
    () => localStorage.getItem('sidebar-collapsed') === 'true'
  )
  const navigate = useNavigate()
  const match = useMatch('/groups/:groupId')
  const activeGroupId = match?.params.groupId ?? null

  const { userId, username } = getIdentity()

  async function loadGroups() {
    try {
      const list = await api.getGroups()
      setGroups(list ?? [])
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to load groups')
    }
  }

  async function loadMe() {
    try {
      const res = await api.getMe()
      setMe(res)
      setFavouriteGroupId(res.preferences.favouriteGroupID)
    } catch {
      // The favourite and the permissions are optional, so keep the current state without a toast.
    } finally {
      setPreferencesLoaded(true)
    }
  }

  // The server clears the favourite on delete and leave, so reload it with the groups.
  function reloadGroups() {
    loadGroups()
    loadMe()
  }

  useEffect(() => {
    reloadGroups()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []) // reloadGroups is intentionally excluded — initial load only

  async function handleToggleFavourite(groupId: string) {
    try {
      const prefs = await api.setPreferences({
        favouriteGroupID: groupId === favouriteGroupId ? '' : groupId,
      })
      setFavouriteGroupId(prefs.favouriteGroupID)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to set favourite group')
    }
  }

  async function handleLogout() {
    try {
      await api.logout()
    } finally {
      disableGoogleAutoSelect()
      navigate('/login')
    }
  }

  async function handleGenerateInvite() {
    try {
      const res = await api.generateInvite()
      setInviteCode(res.code)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to generate invite')
    }
  }

  function handleCopyInvite() {
    navigator.clipboard.writeText(inviteCode)
      .then(() => toast.success('Copied!'))
      .catch(() => toast.error('Failed to copy'))
  }

  return (
    <div className="flex h-screen bg-background text-foreground">
      <Sidebar
        groups={groups}
        activeGroupId={activeGroupId}
        favouriteGroupId={favouriteGroupId}
        onToggleFavourite={handleToggleFavourite}
        username={username}
        canInvite={canInvite(me)}
        canManageUsers={me?.isAdmin ?? false}
        onManageUsers={() => setShowManageUsers(true)}
        collapsed={collapsed}
        onToggle={() => setCollapsed(v => {
          const next = !v
          localStorage.setItem('sidebar-collapsed', String(next))
          if (next) { setShowInvitePanel(false); setInviteCode('') }
          return next
        })}
        onNewGroup={() => setShowCreateGroup(true)}
        onLogout={handleLogout}
        showInvitePanel={showInvitePanel}
        onToggleInvitePanel={() => { setShowInvitePanel(v => !v); setInviteCode('') }}
        inviteCode={inviteCode}
        onGenerateInvite={handleGenerateInvite}
        onCopyInvite={handleCopyInvite}
      />

      <main className="flex-1 overflow-y-auto">
        <Outlet
          context={{ reloadGroups, userId, favouriteGroupId, preferencesLoaded } satisfies ShellContext}
        />
      </main>

      {showCreateGroup && (
        <CreateGroupDialog
          currentUserId={userId}
          onClose={() => setShowCreateGroup(false)}
          onCreated={(groupId) => {
            setShowCreateGroup(false)
            loadGroups()
            navigate(`/groups/${groupId}`)
          }}
        />
      )}

      {showManageUsers && <ManageUsersDialog onClose={() => setShowManageUsers(false)} />}
    </div>
  )
}
