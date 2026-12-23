// frontend/src/App.tsx
import { BrowserRouter, Routes, Route, Navigate, Outlet } from 'react-router-dom'
import { Toaster } from '@/components/ui/sonner'
import { ThemeProvider } from '@/components/ThemeProvider'
import { getIdentity } from '@/api'
import Login from '@/pages/Login'
import Register from '@/pages/Register'
import AppShell from '@/components/AppShell'
import GroupDetail from '@/pages/GroupDetail'
import GroupIndex from '@/pages/GroupIndex'
import HomeRedirect from '@/components/HomeRedirect'
import AdminGroups from '@/pages/AdminGroups'

function ProtectedRoute() {
  const { userId } = getIdentity()
  return userId ? <Outlet /> : <Navigate to="/login" replace />
}

export default function App() {
  return (
    <ThemeProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route path="/register" element={<Register />} />
          <Route element={<ProtectedRoute />}>
            <Route element={<AppShell />}>
              <Route index element={<HomeRedirect />} />
              <Route path="/groups" element={<GroupIndex />} />
              <Route path="/groups/:groupId" element={<GroupDetail />} />
              <Route path="/admin/groups" element={<AdminGroups />} />
            </Route>
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </BrowserRouter>
      <Toaster position="bottom-right" />
    </ThemeProvider>
  )
}
