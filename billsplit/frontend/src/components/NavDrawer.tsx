// frontend/src/components/NavDrawer.tsx
import { useEffect, useState } from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { Menu, X } from 'lucide-react'
import { NavContent, type NavProps } from '@/components/Sidebar'
import { DialogOverlay } from '@/components/ui/dialog'
import { cn, iconTarget } from '@/lib/utils'

// Tailwind's `md` breakpoint, where the docked sidebar replaces the drawer.
const DOCKED_SIDEBAR_QUERY = '(min-width: 768px)'

/** The menu button and the navigation drawer that it opens. */
export default function NavDrawer({ onNewGroup, onManageUsers, onManageFX, ...navProps }: NavProps) {
  const [open, setOpen] = useState(false)

  useEffect(() => {
    const query = window.matchMedia(DOCKED_SIDEBAR_QUERY)
    const closeWhenDocked = () => {
      if (query.matches) setOpen(false)
    }
    query.addEventListener('change', closeWhenDocked)
    return () => query.removeEventListener('change', closeWhenDocked)
  }, [])

  return (
    <DialogPrimitive.Root open={open} onOpenChange={setOpen}>
      <DialogPrimitive.Trigger
        className={cn(iconTarget, 'text-muted-foreground hover:text-foreground transition-colors rounded')}
        aria-label="Open navigation"
      >
        <Menu className="h-5 w-5" />
      </DialogPrimitive.Trigger>
      <DialogPrimitive.Portal>
        <DialogOverlay />
        <DialogPrimitive.Content
          // The drawer has no description. This tells Radix not to warn about it.
          aria-describedby={undefined}
          className="fixed inset-y-0 left-0 z-50 flex w-72 max-w-[85vw] flex-col overflow-y-auto border-r border-border bg-background text-foreground shadow-lg duration-200 pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:slide-out-to-left data-[state=open]:slide-in-from-left"
        >
          <DialogPrimitive.Title className="sr-only">Navigation</DialogPrimitive.Title>
          <NavContent
            {...navProps}
            onSelectGroup={() => setOpen(false)}
            onNewGroup={() => {
              setOpen(false)
              onNewGroup()
            }}
            onManageUsers={() => {
              setOpen(false)
              onManageUsers()
            }}
            onManageFX={() => {
              setOpen(false)
              onManageFX()
            }}
            headerAction={
              <DialogPrimitive.Close
                className={cn(iconTarget, 'text-muted-foreground hover:text-foreground transition-colors rounded')}
                aria-label="Close navigation"
              >
                <X className="h-4 w-4" />
              </DialogPrimitive.Close>
            }
          />
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}
