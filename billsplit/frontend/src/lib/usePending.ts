import { useState } from 'react'

/**
 * Tracks one asynchronous action. `run` ignores a call while an earlier call is pending,
 * and it clears `pending` when the action settles.
 */
export function usePending(): [boolean, (action: () => void | Promise<void>) => Promise<void>] {
  const [pending, setPending] = useState(false)

  async function run(action: () => void | Promise<void>) {
    if (pending) return
    setPending(true)
    try {
      await action()
    } finally {
      setPending(false)
    }
  }

  return [pending, run]
}
