// frontend/src/pages/GroupIndex.tsx
import { Link, useOutletContext } from 'react-router-dom'
import { formatSigned } from '@/lib/money'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { type ShellContext } from '@/components/AppShell'

export default function GroupIndex() {
  const { groups, groupsLoaded, groupsLoadFailed, reloadGroups, openCreateGroup } =
    useOutletContext<ShellContext>()

  if (!groupsLoaded) return <div className="p-4 sm:p-6 text-muted-foreground">Loading...</div>

  const hasGroups = groups.length > 0

  // A list from an earlier load stays on the page if a later load fails.
  if (!hasGroups && groupsLoadFailed) {
    return (
      <div className="p-4 sm:p-6 max-w-2xl mx-auto space-y-3">
        <p role="alert" className="text-muted-foreground">Could not load your groups.</p>
        <Button variant="outline" onClick={reloadGroups}>Try again</Button>
      </div>
    )
  }

  return (
    <div className="p-4 sm:p-6 max-w-2xl mx-auto space-y-4">
      <h1 className="text-2xl font-bold">{hasGroups ? 'Your groups' : 'No groups yet'}</h1>
      {hasGroups ? (
        <ul className="space-y-2">
          {groups.map(g => (
            <li key={g.id}>
              <Link
                to={`/groups/${g.id}`}
                className="flex items-center justify-between gap-3 rounded-lg border border-border px-4 py-3 text-sm ring-offset-background transition-colors hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 coarse:min-h-11"
              >
                <span className="min-w-0 break-words font-medium">{g.name}</span>
                <span
                  className={cn(
                    'shrink-0 whitespace-nowrap tabular-nums font-semibold',
                    g.netBalance.amount >= 0 ? 'text-positive' : 'text-negative',
                  )}
                >
                  {formatSigned(g.netBalance)}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-muted-foreground">Create a group to start splitting expenses.</p>
      )}
      <Button onClick={openCreateGroup}>New group</Button>
    </div>
  )
}
