import { type ClassValue, clsx } from "clsx"
import { twMerge } from "tailwind-merge"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

/** Hit area of an icon-only control that is not a `Button`. */
export const iconTarget =
  "inline-flex shrink-0 items-center justify-center min-h-8 min-w-8 coarse:min-h-11 coarse:min-w-11"
