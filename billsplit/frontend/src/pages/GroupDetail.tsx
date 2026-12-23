import { useState, useEffect, useRef } from 'react'
import { useParams, useOutletContext, useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { ArrowRight, ChevronDown, ChevronLeft, ChevronRight } from 'lucide-react'
import { api, errorMessage, type Group, type GroupEvent, type Settlement } from '@/api'
import { isMember, memberName } from '@/lib/members'
import { balanceClass, formatMoney, formatSigned } from '@/lib/money'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import AddExpenseModal from '@/components/AddExpenseModal'
import AddSettlementModal from '@/components/AddSettlementModal'
import ConfirmDialog from '@/components/ConfirmDialog'
import { type ShellContext } from '@/components/AppShell'

const LIMIT = 20

export default function GroupDetail() {
  const { groupId } = useParams<{ groupId: string }>()
  // The key remounts the page for each group, so no state carries over from the previous one.
  return <GroupPage key={groupId} groupId={groupId!} />
}

/** The arrow between the payer and the payee. Screen readers read it as "to". */
function ArrowTo() {
  // `relative` keeps the absolutely positioned hidden text inside the scroll container.
  return (
    <span className="relative mx-1 text-muted-foreground">
      <ArrowRight className="inline h-3 w-3" aria-hidden="true" />
      <span className="sr-only">to</span>
    </span>
  )
}

function GroupPage({ groupId }: { groupId: string }) {
  const { reloadGroups, reloadGroupsOnly, userId } = useOutletContext<ShellContext>()
  const [group, setGroup] = useState<Group | null>(null)
  const [groupError, setGroupError] = useState<string | null>(null)
  const [events, setEvents] = useState<GroupEvent[]>([])
  const [eventsStatus, setEventsStatus] = useState<'loading' | 'loaded' | 'failed'>('loading')
  const [total, setTotal] = useState(0)
  const [offset, setOffset] = useState(0)
  const [expandedId, setExpandedId] = useState<string | null>(null)
  const [showExpense, setShowExpense] = useState(false)
  // Null while the settlement modal is closed. The prefill is set when a suggested payment opens it.
  const [settlementModal, setSettlementModal] = useState<{ prefill?: Settlement } | null>(null)
  const [expenseToCancel, setExpenseToCancel] = useState<GroupEvent | null>(null)
  const [confirmDeleteGroup, setConfirmDeleteGroup] = useState(false)

  // A response can arrive after the page unmounts, or after the response to a newer request.
  const mounted = useRef(false)
  const latestGroupRequest = useRef(0)
  const latestEventsRequest = useRef(0)

  const navigate = useNavigate()
  const hasOutstandingBalances = Object.values(group?.balances ?? {}).some(b => b.amount !== 0)
  const hasPrevPage = offset > 0
  const hasNextPage = offset + LIMIT < total

  async function loadGroup() {
    if (!mounted.current) return
    const request = ++latestGroupRequest.current
    const isOutdated = () => !mounted.current || request !== latestGroupRequest.current
    setGroupError(null)
    try {
      const g = await api.getGroup(groupId)
      if (isOutdated()) return
      setGroup(g)
    } catch (err) {
      if (isOutdated()) return
      const message = errorMessage(err, 'Failed to load group')
      setGroupError(message)
      toast.error(message)
    }
  }

  async function loadEvents(newOffset: number) {
    if (!mounted.current) return
    const request = ++latestEventsRequest.current
    const isOutdated = () => !mounted.current || request !== latestEventsRequest.current
    setEventsStatus(status => (status === 'failed' ? 'loading' : status))
    try {
      const res = await api.getExpenses(groupId, LIMIT, newOffset)
      if (isOutdated()) return
      const newTotal = res.total ?? 0
      // Cancelling the only entry on the last page leaves that page empty.
      if (newOffset > 0 && newOffset >= newTotal) {
        await loadEvents(newOffset - LIMIT)
        return
      }
      setEvents(res.events ?? [])
      setTotal(newTotal)
      setOffset(newOffset)
      setExpandedId(null)
      setEventsStatus('loaded')
    } catch (err) {
      if (isOutdated()) return
      setEventsStatus('failed')
      toast.error(errorMessage(err, 'Failed to load expenses'))
    }
  }

  function load() {
    loadGroup()
    loadEvents(0)
  }

  useEffect(() => {
    mounted.current = true
    load()
    return () => { mounted.current = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []) // groupId cannot change while the page is mounted

  async function handleDeleteExpense(eventId: string) {
    try {
      await api.deleteExpense(groupId, eventId)
      loadGroup()
      loadEvents(offset)
      reloadGroupsOnly()
    } catch (err) {
      if (!mounted.current) return
      toast.error(errorMessage(err, 'Failed to cancel expense'))
    }
  }

  function refresh() {
    load()
    reloadGroupsOnly()
  }

  async function handleDeleteGroup() {
    try {
      await api.deleteGroup(groupId)
      // Wait, so that the group index does not list the deleted group.
      await reloadGroups()
      // The user can leave the page before the response arrives. Do not move them again.
      if (!mounted.current) return
      toast.success('Group deleted')
      navigate('/groups')
    } catch (err) {
      if (!mounted.current) return
      toast.error(errorMessage(err, 'Failed to delete group'))
    }
  }

  if (!group && groupError) {
    return (
      <div className="p-4 sm:p-6 space-y-3">
        <p role="alert" className="break-words text-muted-foreground">{groupError}</p>
        <Button variant="outline" onClick={load}>Try again</Button>
      </div>
    )
  }
  if (!group) return <div className="p-4 sm:p-6 text-muted-foreground">Loading...</div>

  const nameOf = (id: string) => memberName(group.members, id)
  // An admin can open a group without being a member, but only members can add to it.
  const canWrite = isMember(group.members, userId)
  const byName = ([a]: [string, unknown], [b]: [string, unknown]) => nameOf(a).localeCompare(nameOf(b))

  // Rendered twice, with one copy shown at each width, so that the tab order follows the visual order.
  const deleteGroupSection = (
    <section className="space-y-2 border-t border-border pt-6">
      <h2 className="text-sm font-medium text-muted-foreground uppercase tracking-wider">Delete group</h2>
      <p className="text-sm text-muted-foreground">
        {hasOutstandingBalances
          ? 'Settle all balances before you delete this group.'
          : 'This removes the group and its history for all members.'}
      </p>
      <Button variant="destructive" disabled={hasOutstandingBalances} onClick={() => setConfirmDeleteGroup(true)}>
        Delete group
      </Button>
    </section>
  )

  return (
    <div className="p-4 sm:p-6 max-w-2xl xl:max-w-6xl mx-auto space-y-6">
      {/* Header */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <h1 className="text-2xl font-bold break-words">{group.name}</h1>
          <Badge variant="secondary" className="mt-1">{group.currency}</Badge>
        </div>
        {canWrite && (
          <div className="grid grid-cols-2 gap-2 sm:flex sm:shrink-0">
            <Button onClick={() => setShowExpense(true)}>+ Expense</Button>
            <Button variant="outline" onClick={() => setSettlementModal({})}>+ Settle</Button>
          </div>
        )}
      </div>

      <div className="grid grid-cols-1 gap-6 xl:grid-cols-[minmax(0,22rem)_minmax(0,1fr)] xl:items-start xl:gap-8">
        {/* Left column. The negative margin and the padding keep focus rings inside the scroll box. The 2.5rem is two times the `top-5` offset. */}
        <div className="space-y-6 xl:sticky xl:top-5 xl:-m-1 xl:max-h-[calc(100dvh-2.5rem-env(safe-area-inset-top)-env(safe-area-inset-bottom))] xl:overflow-y-auto xl:p-1">
          {/* Balances */}
          <Card>
            <CardHeader className="pb-3">
              <CardTitle className="text-sm font-medium text-muted-foreground uppercase tracking-wider">
                Balances
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-2">
              {Object.entries(group.balances ?? {}).sort(byName).map(([id, bal]) => (
                <div key={id} className="flex justify-between items-center gap-3">
                  <span className="min-w-0 truncate text-sm">{nameOf(id)}</span>
                  <span className={`shrink-0 whitespace-nowrap tabular-nums text-sm font-semibold ${balanceClass(bal)}`}>
                    {formatSigned(bal)}
                  </span>
                </div>
              ))}
            </CardContent>
          </Card>

          {/* Settle up */}
          {(group.settlements?.length ?? 0) > 0 && (
            <Card>
              <CardHeader className="pb-3">
                <CardTitle className="text-sm font-medium text-muted-foreground uppercase tracking-wider">
                  Settle up
                </CardTitle>
              </CardHeader>
              <CardContent className="space-y-2">
                {group.settlements!.map((s, i) => (
                  <div key={i} className="flex justify-between items-center gap-3">
                    <div className="min-w-0 break-words text-sm">
                      <span className="font-medium">{nameOf(s.from)}</span>{' '}
                      <ArrowTo />{' '}
                      <span className="font-medium">{nameOf(s.to)}</span>
                    </div>
                    <div className="flex shrink-0 items-center gap-3">
                      <span className="whitespace-nowrap tabular-nums text-sm font-semibold">
                        {formatMoney(s.amount)}
                      </span>
                      {canWrite && (
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => setSettlementModal({ prefill: s })}
                        >
                          Pay
                        </Button>
                      )}
                    </div>
                  </div>
                ))}
              </CardContent>
            </Card>
          )}

          <div className="hidden xl:block">{deleteGroupSection}</div>
        </div>

        {/* Right column */}
        <div className="space-y-6">
          {/* History */}
          <div className="space-y-2">
            <h2 className="text-sm font-medium text-muted-foreground uppercase tracking-wider">History</h2>

            {events.length === 0 && (
              <div className="space-y-3 py-4 text-center">
                <p
                  role={eventsStatus === 'failed' ? 'alert' : undefined}
                  className="text-sm text-muted-foreground"
                >
                  {eventsStatus === 'loading' && 'Loading...'}
                  {eventsStatus === 'loaded' && 'No transactions yet.'}
                  {eventsStatus === 'failed' && 'Could not load the history.'}
                </p>
                {eventsStatus === 'failed' && (
                  <Button variant="outline" onClick={() => loadEvents(offset)}>Try again</Button>
                )}
              </div>
            )}

            {events.map(e => {
              const expanded = expandedId === e.id
              const detailsId = `expense-${e.id}-details`
              return (
                <Card key={e.id}>
                  {e.type === 'expense' && (
                    <>
                      <button
                        type="button"
                        aria-expanded={expanded}
                        aria-controls={detailsId}
                        onClick={() => setExpandedId(expanded ? null : e.id)}
                        className="flex w-full justify-between items-start gap-4 rounded-lg px-4 py-3 text-left ring-offset-background transition-colors hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
                      >
                        <span className="min-w-0 break-words">
                          <span className="block font-medium text-sm">{e.description}</span>
                          <span className="block text-xs text-muted-foreground">
                            Paid by {nameOf(e.paidBy!)} · {new Date(e.createdAt).toLocaleDateString()}
                          </span>
                        </span>
                        <span className="shrink-0 text-right">
                          <span className="block whitespace-nowrap tabular-nums font-semibold text-sm">{e.amount && formatMoney(e.amount)}</span>
                          <span className="flex items-center justify-end gap-1 text-xs text-muted-foreground">
                            <ChevronDown className={cn('h-3 w-3 transition-transform', expanded && 'rotate-180')} aria-hidden="true" />
                            splits
                          </span>
                        </span>
                      </button>
                      {/* Always in the page, so that `aria-controls` has a target. */}
                      <div id={detailsId} hidden={!expanded} className="mx-4 py-3 border-t border-border space-y-1">
                        {expanded && (
                          <>
                            {e.originalExpense && (
                              <p className="text-xs tabular-nums text-muted-foreground">
                                Original: {formatMoney(e.originalExpense)}
                              </p>
                            )}
                            {Object.entries(e.splits ?? {})
                              .sort(byName)
                              .map(([id, amount]) => (
                                <div key={id} className="flex justify-between gap-3 text-xs text-muted-foreground max-w-xs">
                                  <span className="min-w-0 truncate">{nameOf(id)}</span>
                                  <span className="shrink-0 whitespace-nowrap tabular-nums">{formatMoney(amount)}</span>
                                </div>
                              ))}
                            {e.createdBy === userId && (
                              <div className="pt-2">
                                <Button size="sm" variant="destructive" onClick={() => setExpenseToCancel(e)}>
                                  Cancel expense
                                </Button>
                              </div>
                            )}
                          </>
                        )}
                      </div>
                    </>
                  )}

                  {e.type === 'settlement' && (
                    <CardContent className="flex justify-between items-center gap-4 py-3 px-4">
                      <div className="min-w-0 break-words">
                        <p className="font-medium text-sm">Settlement</p>
                        <p className="text-xs text-muted-foreground">
                          {nameOf(e.from!)} <ArrowTo /> {nameOf(e.to!)} · {new Date(e.createdAt).toLocaleDateString()}
                        </p>
                      </div>
                      <p className="shrink-0 whitespace-nowrap tabular-nums font-semibold text-sm">{e.amount && formatMoney(e.amount)}</p>
                    </CardContent>
                  )}
                </Card>
              )
            })}
          </div>

          {/* Pagination */}
          {(hasPrevPage || hasNextPage) && (
            <div className="flex items-center gap-2">
              <div className="flex-1">
                {hasPrevPage && (
                  <Button variant="outline" size="sm" onClick={() => loadEvents(offset - LIMIT)}>
                    <ChevronLeft className="mr-1 h-4 w-4" aria-hidden="true" />
                    Prev
                  </Button>
                )}
              </div>
              <span className="text-sm text-muted-foreground tabular-nums">
                {offset + 1}–{Math.min(offset + LIMIT, total)} of {total}
              </span>
              <div className="flex flex-1 justify-end">
                {hasNextPage && (
                  <Button variant="outline" size="sm" onClick={() => loadEvents(offset + LIMIT)}>
                    Next
                    <ChevronRight className="ml-1 h-4 w-4" aria-hidden="true" />
                  </Button>
                )}
              </div>
            </div>
          )}
        </div>
      </div>

      <div className="xl:hidden">{deleteGroupSection}</div>

      {confirmDeleteGroup && (
        <ConfirmDialog
          title="Delete this group?"
          description={`This removes "${group.name}" and its history for all members. You cannot undo this.`}
          confirmLabel="Delete group"
          destructive
          onConfirm={async () => { await handleDeleteGroup(); setConfirmDeleteGroup(false) }}
          onCancel={() => setConfirmDeleteGroup(false)}
        />
      )}
      {expenseToCancel && (
        <ConfirmDialog
          title="Cancel this expense?"
          description={[
            'This removes',
            expenseToCancel.description ? `"${expenseToCancel.description}"` : 'this expense',
            expenseToCancel.amount && `(${formatMoney(expenseToCancel.amount)})`,
            'from the group and updates the balances.',
          ].filter(Boolean).join(' ')}
          confirmLabel="Cancel expense"
          cancelLabel="Keep expense"
          destructive
          onConfirm={async () => { await handleDeleteExpense(expenseToCancel.id); setExpenseToCancel(null) }}
          onCancel={() => setExpenseToCancel(null)}
        />
      )}

      {showExpense && (
        <AddExpenseModal
          group={group}
          currentUserId={userId}
          onClose={() => setShowExpense(false)}
          onSaved={() => { setShowExpense(false); refresh() }}
          onDuplicate={refresh}
        />
      )}
      {settlementModal && (
        <AddSettlementModal
          group={group}
          onClose={() => setSettlementModal(null)}
          onSaved={() => { setSettlementModal(null); refresh() }}
          initialFrom={settlementModal.prefill?.from}
          initialTo={settlementModal.prefill?.to}
          initialAmount={settlementModal.prefill?.amount}
        />
      )}
    </div>
  )
}
