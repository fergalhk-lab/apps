// frontend/src/components/Sidebar.tsx
import { type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { Sun, Moon, Monitor, Plus, ChevronLeft, ChevronRight, LogOut, Star } from 'lucide-react'
import { type Group } from '@/api'
import { formatSigned } from '@/lib/money'
import { cn, iconTarget } from '@/lib/utils'
import { useTheme } from '@/components/ThemeProvider'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import { groupInitial } from '@/components/sidebar-utils'

export interface NavProps {
  groups: Group[]
  activeGroupId: string | null
  favouriteGroupId: string
  onToggleFavourite: (groupId: string) => void
  username: string
  canInvite: boolean
  canManageUsers: boolean
  onManageUsers: () => void
  canManageFX: boolean
  onManageFX: () => void
  onNewGroup: () => void
  onLogout: () => void
  showInvitePanel: boolean
  onToggleInvitePanel: () => void
  inviteCode: string
  onGenerateInvite: () => void
  onCopyInvite: () => void
}

interface NavContentProps extends NavProps {
  collapsed?: boolean
  /** The button at the end of the header: the collapse toggle or the drawer's close button. */
  headerAction: ReactNode
  onSelectGroup?: () => void
}

/** The navigation content, shared by the docked sidebar and the drawer. */
export function NavContent({
  groups,
  activeGroupId,
  favouriteGroupId,
  onToggleFavourite,
  username,
  canInvite,
  canManageUsers,
  onManageUsers,
  canManageFX,
  onManageFX,
  collapsed = false,
  headerAction,
  onSelectGroup,
  onNewGroup,
  onLogout,
  showInvitePanel,
  onToggleInvitePanel,
  inviteCode,
  onGenerateInvite,
  onCopyInvite,
}: NavContentProps) {
  const { theme, setTheme } = useTheme()

  function cycleTheme() {
    if (theme === 'system') setTheme('light')
    else if (theme === 'light') setTheme('dark')
    else setTheme('system')
  }

  const ThemeIcon = theme === 'light' ? Sun : theme === 'dark' ? Moon : Monitor

  return (
    <>
      {/* Logo + header action */}
      <div className={`flex items-center py-2.5 coarse:py-1 ${collapsed ? 'justify-center px-0' : 'justify-between pl-4 pr-3 coarse:pr-1.5'}`}>
        {!collapsed && <span className="font-bold text-lg">BillSplit</span>}
        {headerAction}
      </div>

      {/* Groups list. On a short screen it keeps this height, and the whole column scrolls. */}
      <div className="flex-1 min-h-28 overflow-y-auto py-2">
        {!collapsed && (
          <p className="px-4 py-1 text-xs font-medium text-muted-foreground uppercase tracking-wider">
            Groups
          </p>
        )}

        {groups.map(g =>
          collapsed ? (
            <Link
              key={g.id}
              to={`/groups/${g.id}`}
              onClick={onSelectGroup}
              title={g.name}
              aria-label={g.name}
              className="flex items-center justify-center py-1 mx-1 my-0.5 coarse:mx-0 coarse:min-h-11"
            >
              <span
                className={`w-7 h-7 rounded-md flex items-center justify-center text-xs font-bold transition-all ${
                  g.id === activeGroupId
                    ? 'bg-primary text-primary-foreground ring-2 ring-primary ring-offset-1 ring-offset-background'
                    : 'bg-muted text-foreground'
                }`}
              >
                {groupInitial(g.name)}
              </span>
            </Link>
          ) : (
            <div
              key={g.id}
              className={`flex items-center text-sm rounded-md mx-2 my-0.5 transition-colors ${
                g.id === activeGroupId
                  ? 'bg-primary/[0.04] text-primary font-medium ring-1 ring-inset ring-primary/30'
                  : 'text-foreground hover:bg-muted/50'
              }`}
            >
              <button
                type="button"
                onClick={() => onToggleFavourite(g.id)}
                aria-pressed={g.id === favouriteGroupId}
                aria-label={
                  g.id === favouriteGroupId
                    ? `Remove ${g.name} as favourite`
                    : `Set ${g.name} as favourite`
                }
                className={cn(iconTarget, 'ml-1 coarse:ml-0 rounded text-muted-foreground hover:text-foreground transition-colors')}
              >
                <Star className="h-4 w-4" fill={g.id === favouriteGroupId ? 'currentColor' : 'none'} />
              </button>
              <Link
                to={`/groups/${g.id}`}
                onClick={onSelectGroup}
                className="flex-1 min-w-0 flex items-center justify-between pl-0 pr-4 py-2 coarse:min-h-11"
              >
                <span className="truncate">{g.name}</span>
                <span
                  className={`text-xs font-medium tabular-nums ml-2 flex-shrink-0 ${
                    g.netBalance.amount >= 0 ? 'text-positive' : 'text-negative'
                  }`}
                >
                  {formatSigned(g.netBalance)}
                </span>
              </Link>
            </div>
          )
        )}

        {/* New group button */}
        {collapsed ? (
          <button
            onClick={onNewGroup}
            title="New group"
            aria-label="New group"
            className="flex items-center justify-center mx-1 my-0.5 w-[calc(100%-0.5rem)] min-h-8 coarse:mx-0 coarse:w-full coarse:min-h-11 text-muted-foreground hover:text-foreground transition-colors"
          >
            <Plus className="h-4 w-4" />
          </button>
        ) : (
          <button
            onClick={onNewGroup}
            className="flex items-center gap-1 px-4 py-2 mx-2 mt-1 text-sm text-muted-foreground hover:text-foreground hover:bg-muted rounded-md w-[calc(100%-1rem)] coarse:min-h-11 transition-colors"
          >
            <Plus className="h-3 w-3" />
            New group
          </button>
        )}
      </div>

      <Separator />

      {/* Invite, user management and FX admin — hidden when collapsed */}
      {!collapsed && (canInvite || canManageUsers || canManageFX) && (
        <div className="px-4 py-1">
          {canInvite && (
            <div>
              <button
                onClick={onToggleInvitePanel}
                className="flex items-center min-h-6 coarse:min-h-11 text-xs text-muted-foreground hover:text-foreground transition-colors"
              >
                Generate invite
              </button>
              {showInvitePanel && (
                <div className="mt-1 mb-1 space-y-2">
                  <Button size="sm" variant="outline" className="w-full text-xs" onClick={onGenerateInvite}>
                    Generate
                  </Button>
                  {inviteCode && (
                    <div className="flex gap-1">
                      <input
                        readOnly
                        value={inviteCode}
                        className="flex-1 min-w-0 text-xs border rounded px-2 py-1 bg-muted font-mono coarse:min-h-11"
                      />
                      <Button
                        size="sm"
                        variant="outline"
                        className="text-xs px-2"
                        onClick={onCopyInvite}
                      >
                        Copy
                      </Button>
                    </div>
                  )}
                </div>
              )}
            </div>
          )}
          {canManageUsers && (
            <div>
              <button
                onClick={onManageUsers}
                className="flex items-center min-h-6 coarse:min-h-11 text-xs text-muted-foreground hover:text-foreground transition-colors"
              >
                Manage users
              </button>
            </div>
          )}
          {canManageFX && (
            <div>
              <button
                onClick={onManageFX}
                className="flex items-center min-h-6 coarse:min-h-11 text-xs text-muted-foreground hover:text-foreground transition-colors"
              >
                FX admin
              </button>
            </div>
          )}
        </div>
      )}

      {/* Bottom: username, logout and theme toggle */}
      {collapsed ? (
        <div className="flex flex-col items-center py-1 gap-1">
          <button
            onClick={onLogout}
            title="Log out"
            aria-label="Log out"
            className={cn(iconTarget, 'rounded text-muted-foreground hover:text-foreground transition-colors')}
          >
            <LogOut className="h-4 w-4" />
          </button>
          <button
            onClick={cycleTheme}
            className={cn(iconTarget, 'rounded text-muted-foreground hover:text-foreground transition-colors')}
            title={`Theme: ${theme}`}
            aria-label={`Switch theme (current: ${theme})`}
          >
            <ThemeIcon className="h-4 w-4" />
          </button>
        </div>
      ) : (
        <div className="pl-4 pr-2 coarse:pr-0.5 py-1.5 coarse:py-1 flex items-center gap-1">
          <span title={username} className="flex-1 min-w-0 truncate text-sm text-muted-foreground">
            {username}
          </span>
          <Button variant="ghost" size="sm" onClick={onLogout} className="shrink-0 px-2 text-muted-foreground">
            <LogOut className="mr-1.5 h-4 w-4" />
            Log out
          </Button>
          <button
            onClick={cycleTheme}
            className={cn(iconTarget, 'rounded text-muted-foreground hover:text-foreground transition-colors')}
            title={`Theme: ${theme}`}
            aria-label={`Switch theme (current: ${theme})`}
          >
            <ThemeIcon className="h-4 w-4" />
          </button>
        </div>
      )}
    </>
  )
}

interface SidebarProps extends NavProps {
  collapsed: boolean
  onToggle: () => void
}

export default function Sidebar({ collapsed, onToggle, ...navProps }: SidebarProps) {
  return (
    <aside
      className={`hidden md:flex flex-shrink-0 overflow-y-auto border-r border-border flex-col transition-all duration-200 pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] ${
        collapsed
          // The extra pixel on touch screens is the border, so that 44 px remain for the controls.
          ? 'w-[calc(2.75rem+env(safe-area-inset-left))] coarse:w-[calc(2.75rem+1px+env(safe-area-inset-left))]'
          : 'w-[calc(14rem+env(safe-area-inset-left))]'
      }`}
    >
      <NavContent
        {...navProps}
        collapsed={collapsed}
        headerAction={
          <button
            onClick={onToggle}
            className={cn(iconTarget, 'rounded text-muted-foreground hover:text-foreground transition-colors')}
            title={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
            aria-expanded={!collapsed}
            aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
          >
            {collapsed ? <ChevronRight className="h-4 w-4" /> : <ChevronLeft className="h-4 w-4" />}
          </button>
        }
      />
    </aside>
  )
}
