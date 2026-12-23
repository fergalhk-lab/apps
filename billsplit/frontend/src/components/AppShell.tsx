// frontend/src/components/AppShell.tsx
import { useEffect, useRef, useState } from 'react'
import { Outlet, useMatch, useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { api, errorMessage, getIdentity, type Group, type Me } from '@/api'
import { disableGoogleAutoSelect } from '@/lib/googleIdentity'
import Sidebar, { type NavProps } from '@/components/Sidebar'
import NavDrawer from '@/components/NavDrawer'
import CreateGroupDialog from '@/components/CreateGroupDialog'
import ManageUsersDialog from '@/components/ManageUsersDialog'
import FXAdminDialog from '@/components/FXAdminDialog'

export type ShellContext = {
  /** Reloads the groups and the user's own record. Settles when the group load completes or fails. */
  reloadGroups: () => Promise<void>
  /** Reloads the groups only. Use it after a change that cannot affect the user's own record. */
  reloadGroupsOnly: () => Promise<void>
  userId: string
  favouriteGroupId: string
  preferencesLoaded: boolean
  groups: Group[]
  /** True after the first group load completes or fails. */
  groupsLoaded: boolean
  /** True if the most recent group load failed. */
  groupsLoadFailed: boolean
  openCreateGroup: () => void
}

export default function AppShell() {
  const [groups, setGroups] = useState<Group[]>([])
  const [me, setMe] = useState<Me | null>(null)
  const [groupsLoaded, setGroupsLoaded] = useState(false)
  const [groupsLoadFailed, setGroupsLoadFailed] = useState(false)
  const [favouriteGroupId, setFavouriteGroupId] = useState('')
  const [preferencesLoaded, setPreferencesLoaded] = useState(false)
  const [showCreateGroup, setShowCreateGroup] = useState(false)
  const [showManageUsers, setShowManageUsers] = useState(false)
  const [showFXAdmin, setShowFXAdmin] = useState(false)
  const [showInvitePanel, setShowInvitePanel] = useState(false)
  const [inviteCode, setInviteCode] = useState('')
  const [collapsed, setCollapsed] = useState(
    () => localStorage.getItem('sidebar-collapsed') === 'true'
  )
  const navigate = useNavigate()
  const match = useMatch('/groups/:groupId')
  const activeGroupId = match?.params.groupId ?? null
  const activeGroup = groups.find(g => g.id === activeGroupId)

  const { userId, username } = getIdentity()

  // A response can arrive after the response to a newer request.
  const latestGroupsRequest = useRef(0)

  async function loadGroups() {
    const request = ++latestGroupsRequest.current
    const isOutdated = () => request !== latestGroupsRequest.current
    try {
      const list = await api.getGroups()
      if (isOutdated()) return
      setGroups(list ?? [])
      setGroupsLoadFailed(false)
    } catch (err) {
      if (isOutdated()) return
      setGroupsLoadFailed(true)
      toast.error(errorMessage(err, 'Failed to load groups'))
    } finally {
      setGroupsLoaded(true)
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
    const groupsLoad = loadGroups()
    loadMe()
    return groupsLoad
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
      toast.error(errorMessage(err, 'Failed to set favourite group'))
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
      toast.error(errorMessage(err, 'Failed to generate invite'))
    }
  }

  function handleCopyInvite() {
    navigator.clipboard.writeText(inviteCode)
      .then(() => toast.success('Copied!'))
      .catch(() => toast.error('Failed to copy'))
  }

  function openCreateGroup() {
    setShowCreateGroup(true)
  }

  const navProps: NavProps = {
    groups,
    activeGroupId,
    favouriteGroupId,
    onToggleFavourite: handleToggleFavourite,
    username,
    canInvite: me?.capabilities.invite ?? false,
    canManageUsers: me?.capabilities.manageUsers ?? false,
    onManageUsers: () => setShowManageUsers(true),
    canManageFX: me?.capabilities.manageFX ?? false,
    onManageFX: () => setShowFXAdmin(true),
    canManageGroups: me?.capabilities.manageGroups ?? false,
    onNewGroup: openCreateGroup,
    onLogout: handleLogout,
    showInvitePanel,
    onToggleInvitePanel: () => { setShowInvitePanel(v => !v); setInviteCode('') },
    inviteCode,
    onGenerateInvite: handleGenerateInvite,
    onCopyInvite: handleCopyInvite,
  }

  return (
    <div className="flex flex-col md:flex-row h-dvh bg-background text-foreground">
      <header className="md:hidden flex flex-shrink-0 items-center gap-2 border-b border-border h-[calc(3.5rem+env(safe-area-inset-top))] pt-[env(safe-area-inset-top)] pl-[calc(0.5rem+env(safe-area-inset-left))] pr-[calc(1rem+env(safe-area-inset-right))]">
        <NavDrawer {...navProps} />
        <span className="min-w-0 truncate font-bold text-lg">{activeGroup?.name ?? 'BillSplit'}</span>
      </header>

      <Sidebar
        {...navProps}
        collapsed={collapsed}
        onToggle={() => setCollapsed(v => {
          const next = !v
          localStorage.setItem('sidebar-collapsed', String(next))
          if (next) { setShowInvitePanel(false); setInviteCode('') }
          return next
        })}
      />

      {/* The top bar covers the top inset below md, and the sidebar covers the left inset from md. */}
      <main className="flex-1 min-w-0 overflow-y-auto pr-[env(safe-area-inset-right)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] md:pt-[env(safe-area-inset-top)] md:pl-0">
        <Outlet
          context={{
            reloadGroups,
            reloadGroupsOnly: loadGroups,
            userId,
            favouriteGroupId,
            preferencesLoaded,
            groups,
            groupsLoaded,
            groupsLoadFailed,
            openCreateGroup,
          } satisfies ShellContext}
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

      {showManageUsers && (
        <ManageUsersDialog currentUserId={userId} onClose={() => setShowManageUsers(false)} />
      )}
      {showFXAdmin && <FXAdminDialog onClose={() => setShowFXAdmin(false)} />}
    </div>
  )
}
