import type { JSX } from 'react'
import { Link, Navigate, Route, Routes } from 'react-router-dom'
import { Layout } from './Layout'
import { Empty, Mark } from './components'
import { ApprovalsPage } from './pages/Approvals'
import { ApiKeysPage } from './pages/ApiKeys'
import { AuditPage } from './pages/Audit'
import { BlueprintsPage } from './pages/Blueprints'
import { TiersPage } from './pages/Tiers'
import { NotificationsPage } from './pages/Notifications'
import { LoginPage } from './pages/Login'
import { ChangePasswordPage } from './pages/ChangePassword'
import { LocalUsersPage } from './pages/LocalUsers'
import { SignInPage } from './pages/SignIn'
import { IntegrationsPage } from './pages/Integrations'
import { NewRequestPage } from './pages/NewRequest'
import { RequestPage } from './pages/RequestDetail'
import { RequestsPage } from './pages/Requests'
import { TeamPage } from './pages/Team'
import { TeamsPage } from './pages/Teams'
import { Session, useMe } from './session'
import { startLogin } from './auth'
import { Button } from '@/ui/button'

function SignedOut() {
  return (
    <div className="mx-auto mt-[18vh] max-w-md px-4 text-center [&>svg]:mx-auto [&>svg]:mb-3.5">
      <Mark size={44} />
      <h1>You're signed out</h1>
      <p className="text-muted-foreground">Your session ended on this device.</p>
      <Button onClick={() => void startLogin('/')}>Sign in again</Button>
    </div>
  )
}

function AdminOnly({ children }: { children: JSX.Element }) {
  const me = useMe()
  if (me.role !== 'admin') {
    return (
      <Empty title="Administrators only">
        <p>Your account can request projects but cannot change how they are set up.</p>
        <Button asChild variant="outline">
          <Link className="no-underline" to="/">Back to requests</Link>
        </Button></Empty>
    )
  }
  return children
}

function ApproverOnly({ children }: { children: JSX.Element }) {
  const me = useMe()
  if (me.role !== 'admin' && me.role !== 'engineer') {
    return (
      <Empty title="Administrators and platform engineers only">
        <p>Your account can request projects but cannot approve them.</p>
        <Button asChild variant="outline">
          <Link className="no-underline" to="/">Back to requests</Link>
        </Button></Empty>
    )
  }
  return children
}

function NotFound() {
  return (
    <Empty title="That page doesn't exist">
      <Button asChild variant="outline">
          <Link className="no-underline" to="/">Go to requests</Link>
        </Button></Empty>
  )
}

export function App() {
  return (
    <Session>
      <Routes>
        <Route path="/signed-out" element={<SignedOut />} />
        <Route path="/login" element={<LoginPage />} />
        <Route path="/callback" element={null} />
        <Route element={<Layout />}>
          <Route index element={<RequestsPage />} />
          <Route path="new" element={<NewRequestPage />} />
          <Route path="applications" element={<TeamsPage />} />
          <Route path="applications/:name" element={<TeamPage />} />
          <Route path="requests/:id" element={<RequestPage />} />
          <Route path="requests" element={<Navigate to="/" replace />} />
          <Route path="admin/approvals" element={<ApproverOnly><ApprovalsPage /></ApproverOnly>} />
          <Route path="admin/integrations" element={<AdminOnly><IntegrationsPage /></AdminOnly>} />
          <Route path="admin/service-bundles" element={<AdminOnly><BlueprintsPage /></AdminOnly>} />
          <Route path="admin/tiers" element={<AdminOnly><TiersPage /></AdminOnly>} />
          <Route path="admin/notifications" element={<AdminOnly><NotificationsPage /></AdminOnly>} />
          <Route path="admin/users" element={<AdminOnly><LocalUsersPage /></AdminOnly>} />
          <Route path="admin/api-keys" element={<AdminOnly><ApiKeysPage /></AdminOnly>} />
          <Route path="admin/sign-in" element={<AdminOnly><SignInPage /></AdminOnly>} />
          <Route path="account/password" element={<ChangePasswordPage />} />
          <Route path="admin/audit" element={<AdminOnly><AuditPage /></AdminOnly>} />
          <Route path="*" element={<NotFound />} />
        </Route>
      </Routes>
    </Session>
  )
}
