// frontend/src/components/NavDrawer.tsx
import { useEffect, useState } from 'react'
import { Content as DialogPrimitiveContent } from '@radix-ui/react-dialog'
import { Menu, X } from 'lucide-react'
import { NavContent, type NavProps } from '@/components/Sidebar'
import { Dialog, DialogClose, DialogOverlay, DialogPortal, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import { iconButton } from '@/lib/utils'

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
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        className={iconButton}
        aria-label="Open navigation"
      >
        <Menu className="h-5 w-5" />
      </DialogTrigger>
      <DialogPortal>
        <DialogOverlay />
        <DialogPrimitiveContent
          // The drawer has no description. This tells Radix not to warn about it.
          aria-describedby={undefined}
          className="fixed inset-y-0 left-0 z-50 flex w-72 max-w-[85vw] flex-col overflow-y-auto border-r border-border bg-background text-foreground shadow-lg duration-200 pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:slide-out-to-left data-[state=open]:slide-in-from-left"
        >
          <DialogTitle className="sr-only">Navigation</DialogTitle>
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
              <DialogClose
                className={iconButton}
                aria-label="Close navigation"
              >
                <X className="h-4 w-4" />
              </DialogClose>
            }
          />
        </DialogPrimitiveContent>
      </DialogPortal>
    </Dialog>
  )
}
