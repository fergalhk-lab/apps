import { useCallback, useEffect, useRef } from 'react'

/**
 * Guards against a response that arrives after the response to a newer request, or after
 * the component unmounts. Call the returned function at the start of each request. It
 * returns a check that is true when the caller must discard the response.
 */
export function useLatestRequest(): () => () => boolean {
  const latest = useRef(0)

  useEffect(() => () => { latest.current++ }, [])

  return useCallback(() => {
    const request = ++latest.current
    return () => request !== latest.current
  }, [])
}
