import { useEffect } from 'react'
import { NavLink, Outlet, useNavigate } from 'react-router-dom'
import { api } from './api'
import { useLoad } from './hooks'
import { approvalsChanged, waitingPath } from './pages/Approvals'
import type { RequestRecord } from './types'
import { signOut } from './auth'
import { Mark } from './components'
import { useMe } from './session'
import { Badge } from '@/ui/badge'
import { Button } from '@/ui/button'

export function Layout() {
  const me = useMe()
  const navigate = useNavigate()
  // Admins see how many requests are waiting for them. A failed check just hides the number.
  const waiting = useLoad(async (s) => (me.role === 'admin' ? (await api<RequestRecord[]>(waitingPath, { signal: s })).filter((r) => r.requested_by !== me.email).length : 0), [me.role], () => 20000)
  const count = waiting.data ?? 0
  const reloadWaiting = waiting.reload
  useEffect(() => {
    window.addEventListener(approvalsChanged, reloadWaiting)
    return () => window.removeEventListener(approvalsChanged, reloadWaiting)
  }, [reloadWaiting])
  const leave = async () => {
    await signOut()
    navigate('/signed-out', { replace: true })
  }
  const link = 'shrink-0 rounded-md px-2.5 py-1.5 text-sm font-medium whitespace-nowrap text-muted-foreground no-underline hover:bg-muted hover:text-foreground aria-[current=page]:bg-muted aria-[current=page]:text-foreground'
  return (
    <>
      <a className="sr-only" href="#main">Skip to content</a>
      <header className="sticky top-0 z-10 border-b bg-background">
        <div className="mx-auto flex max-w-[1080px] flex-wrap items-center gap-x-5 gap-y-1 px-4 py-2">
          <NavLink to="/" className="flex items-center gap-2 text-lg font-semibold text-foreground no-underline" end>
            <Mark /> Plinth
          </NavLink>
          <nav className="order-3 flex w-full gap-0.5 overflow-x-auto [scrollbar-width:none] md:order-none md:w-auto md:flex-1 md:flex-wrap" aria-label="Main">
            <NavLink to="/" className={link} end>Requests</NavLink>
            <NavLink to="/new" className={link}>New request</NavLink>
            <NavLink to="/teams" className={link}>Teams</NavLink>
            {me.role === 'admin' && (
              <>
                <span className="hidden self-center pr-1 pl-3 text-xs tracking-wide text-muted-foreground uppercase lg:inline" aria-hidden="true">Admin</span>
                <NavLink to="/admin/approvals" className={link} aria-label={count > 0 ? `Approvals, ${count} waiting for you` : 'Approvals'}>
                  Approvals{count > 0 && <Badge className="ml-1.5" aria-hidden="true">{count}</Badge>}
                </NavLink>
                <NavLink to="/admin/integrations" className={link}>Integrations</NavLink>
                <NavLink to="/admin/blueprints" className={link}>Blueprints</NavLink>
                <NavLink to="/admin/tiers" className={link}>Quota tiers</NavLink>
                <NavLink to="/admin/users" className={link}>Users</NavLink>
                <NavLink to="/admin/sign-in" className={link}>Sign-in</NavLink>
                <NavLink to="/admin/notifications" className={link}>Notifications</NavLink>
                <NavLink to="/admin/audit" className={link}>Audit log</NavLink>
              </>
            )}
          </nav>
          <div className="ml-auto flex items-center gap-2.5 text-sm text-muted-foreground">
            <span className="hidden sm:inline">{me.email}</span>
            {me.role === 'admin' && <Badge variant="secondary">admin</Badge>}
            {me.role === 'engineer' && <Badge variant="secondary">engineer</Badge>}
            {me.auth_source === 'local' && (
              <Button asChild variant="ghost" size="sm">
                <NavLink to="/account/password" className="no-underline">Change password</NavLink>
              </Button>
            )}
            <Button variant="ghost" size="sm" onClick={leave}>Sign out</Button>
          </div>
        </div>
      </header>
      <main id="main" className="page">
        <Outlet />
      </main>
    </>
  )
}
