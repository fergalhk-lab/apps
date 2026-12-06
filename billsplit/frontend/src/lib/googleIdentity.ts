// frontend/src/lib/googleIdentity.ts

type CredentialResponse = { credential: string }

type GoogleAccounts = {
  id: {
    initialize: (config: { client_id: string; callback: (r: CredentialResponse) => void }) => void
    renderButton: (el: HTMLElement, options: Record<string, unknown>) => void
    disableAutoSelect: () => void
  }
}

declare global {
  interface Window {
    google?: { accounts: GoogleAccounts }
  }
}

const SCRIPT_SRC = 'https://accounts.google.com/gsi/client'
let loading: Promise<void> | null = null

export function loadGoogleIdentity(): Promise<void> {
  if (loading) return loading
  loading = new Promise<void>((resolve, reject) => {
    const script = document.createElement('script')
    script.src = SCRIPT_SRC
    script.async = true
    script.onload = () => resolve()
    script.onerror = () => {
      loading = null
      script.remove()
      reject(new Error('Failed to load Google sign-in'))
    }
    document.head.appendChild(script)
  })
  return loading
}

export function renderGoogleButton(
  el: HTMLElement,
  clientId: string,
  onCredential: (credential: string) => void,
): void {
  const accounts = window.google?.accounts
  if (!accounts) return
  accounts.id.initialize({
    client_id: clientId,
    callback: r => onCredential(r.credential),
  })
  accounts.id.renderButton(el, { type: 'standard', theme: 'outline', size: 'large', text: 'signin_with' })
}

export function disableGoogleAutoSelect(): void {
  window.google?.accounts.id.disableAutoSelect()
}
