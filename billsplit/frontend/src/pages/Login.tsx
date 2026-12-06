// frontend/src/pages/Login.tsx
import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { api } from '@/api'
import { loadGoogleIdentity, renderGoogleButton } from '@/lib/googleIdentity'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

export default function Login() {
  const [error, setError] = useState('')
  const buttonRef = useRef<HTMLDivElement>(null)
  const navigate = useNavigate()

  useEffect(() => {
    let cancelled = false

    async function onCredential(credential: string) {
      setError('')
      try {
        const result = await api.googleLogin(credential)
        if (result.kind === 'notRegistered') {
          navigate('/register', { state: { credential } })
        } else {
          navigate('/groups')
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Sign in failed')
      }
    }

    async function setup() {
      try {
        const [{ googleClientId }] = await Promise.all([api.getAuthConfig(), loadGoogleIdentity()])
        if (cancelled || !buttonRef.current) return
        renderGoogleButton(buttonRef.current, googleClientId, onCredential)
      } catch (err) {
        if (!cancelled) setError(err instanceof Error ? err.message : 'Could not load Google sign-in')
      }
    }

    setup()
    return () => {
      cancelled = true
    }
  }, [navigate])

  return (
    <div className="min-h-screen flex items-center justify-center bg-background px-4">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle className="text-2xl">BillSplit</CardTitle>
          <CardDescription>Sign in with your Google account</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div ref={buttonRef} className="flex justify-center" />
          {error && <p className="text-sm text-destructive">{error}</p>}
        </CardContent>
      </Card>
    </div>
  )
}
