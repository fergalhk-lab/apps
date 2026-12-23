import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import { api, errorMessage, type AdminGroup } from '@/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

export default function AdminGroups() {
  // Null until a load succeeds.
  const [groups, setGroups] = useState<AdminGroup[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  // Each new value loads the groups again.
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    // A response can arrive after the page unmounts.
    let ignore = false
    api.getAllGroups().then(
      list => {
        if (!ignore) setGroups(list ?? [])
      },
      err => {
        if (ignore) return
        const message = errorMessage(err, 'Failed to load groups')
        setError(message)
        toast.error(message)
      },
    )
    return () => { ignore = true }
  }, [attempt])

  function retry() {
    setError(null)
    setAttempt(n => n + 1)
  }

  if (error) {
    return (
      <div className="p-4 sm:p-6 max-w-2xl mx-auto space-y-3">
        <p role="alert" className="break-words text-muted-foreground">{error}</p>
        <Button variant="outline" onClick={retry}>Try again</Button>
      </div>
    )
  }
  if (!groups) return <div className="p-4 sm:p-6 text-muted-foreground">Loading...</div>

  return (
    <div className="p-4 sm:p-6 max-w-2xl mx-auto space-y-4">
      <h1 className="text-2xl font-bold">All groups</h1>
      {groups.length === 0 ? (
        <p className="text-muted-foreground">No groups.</p>
      ) : (
        <>
          <p className="text-sm text-muted-foreground">
            {groups.length === 1 ? '1 group' : `${groups.length} groups`}
          </p>
          <ul className="space-y-2">
            {groups.map(g => (
              <li key={g.id}>
                <Link
                  to={`/groups/${g.id}`}
                  className="flex items-center justify-between gap-3 rounded-lg border border-border px-4 py-3 text-sm ring-offset-background transition-colors hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 coarse:min-h-11"
                >
                  <span className="min-w-0 break-words">
                    <span className="block font-medium">{g.name}</span>
                    <span className="block text-muted-foreground">
                      {g.members.map(m => m.username).join(', ') || 'No members'}
                    </span>
                  </span>
                  <Badge variant="secondary" className="shrink-0">{g.currency}</Badge>
                </Link>
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  )
}
