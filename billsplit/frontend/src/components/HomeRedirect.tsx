// frontend/src/components/HomeRedirect.tsx
import { Navigate, useOutletContext } from 'react-router-dom'
import { type ShellContext } from '@/components/AppShell'

export default function HomeRedirect() {
  const { favouriteGroupId, configLoaded } = useOutletContext<ShellContext>()
  if (!configLoaded) return null
  return <Navigate replace to={favouriteGroupId ? `/groups/${favouriteGroupId}` : '/groups'} />
}
