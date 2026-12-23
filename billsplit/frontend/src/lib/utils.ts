import { type ClassValue, clsx } from "clsx"
import { twMerge } from "tailwind-merge"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

/** Container of the signed-out pages. It keeps the content clear of the safe-area insets. */
export const authPage =
  "min-h-screen flex items-center justify-center bg-background pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] pl-[calc(1rem+env(safe-area-inset-left))] pr-[calc(1rem+env(safe-area-inset-right))]"

/** Hit area of an icon-only control that is not a `Button`. */
export const iconTarget =
  "inline-flex shrink-0 items-center justify-center min-h-8 min-w-8 coarse:min-h-11 coarse:min-w-11"

/** An icon-only control that is not a `Button`. */
export const iconButton = `${iconTarget} rounded text-muted-foreground hover:text-foreground transition-colors`

/** A row that is the current selection in a list. */
export const selectedRow =
  "bg-primary/[0.04] text-primary font-medium ring-1 ring-inset ring-primary/30"
