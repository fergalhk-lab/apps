// frontend/src/pages/Register.tsx
import { useState } from 'react'
import { useNavigate, useLocation, Navigate, Link } from 'react-router-dom'
import { api } from '@/api'
import { authPage } from '@/lib/utils'
import { usePending } from '@/lib/usePending'
import { Button } from '@/components/ui/button'
import { FormError } from '@/components/ui/form-error'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

export default function Register() {
  const [username, setUsername] = useState('')
  const [inviteCode, setInviteCode] = useState('')
  const [error, setError] = useState('')
  const [pending, run] = usePending()
  const navigate = useNavigate()
  const location = useLocation()
  const credential: string | undefined = location.state?.credential

  if (!credential) return <Navigate to="/login" replace />

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    await run(async () => {
      try {
        await api.register(credential!, username, inviteCode)
        navigate('/')
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Registration failed')
      }
    })
  }

  return (
    <div className={authPage}>
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle className="text-2xl">BillSplit</CardTitle>
          <CardDescription>Create your account</CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSubmit} className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="username">Username</Label>
              <Input
                id="username"
                placeholder="Username"
                autoCapitalize="off"
                autoComplete="username"
                value={username}
                onChange={e => setUsername(e.target.value)}
                required
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="invite">Invite code</Label>
              <Input
                id="invite"
                placeholder="Invite code"
                autoCapitalize="off"
                autoCorrect="off"
                spellCheck={false}
                value={inviteCode}
                onChange={e => setInviteCode(e.target.value)}
                required
              />
            </div>
            <FormError message={error} />
            <Button type="submit" className="w-full" pending={pending}>Create account</Button>
          </form>
          <p className="mt-4 text-sm text-center text-muted-foreground">
            Already have an account?{' '}
            <Link to="/login" className="text-primary hover:underline">
              Sign in
            </Link>
          </p>
        </CardContent>
      </Card>
    </div>
  )
}
