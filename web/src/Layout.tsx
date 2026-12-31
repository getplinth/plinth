import { useEffect, useState } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { Bell, CircleCheck, Gauge, History, KeyRound, LayoutTemplate, List, Lock, Menu, Plug, Plus, UserRound, Users, type LucideIcon } from 'lucide-react'
import { api } from './api'
import { useLoad } from './hooks'
import { approvalsChanged, waitingPath } from './pages/Approvals'
import type { RequestRecord } from './types'
import { signOut } from './auth'
import { Mark } from './components'
import { useMe } from './session'
import type { ReactNode } from 'react'
import { Badge } from '@/ui/badge'
import { Button } from '@/ui/button'

const link = 'flex items-center gap-2 rounded-md px-2 py-1.5 text-sm font-medium text-sidebar-foreground no-underline hover:bg-sidebar-accent hover:text-sidebar-accent-foreground aria-[current=page]:bg-sidebar-primary aria-[current=page]:text-sidebar-primary-foreground'

function Item({ to, icon: Icon, label, end, name, children }: { to: string; icon: LucideIcon; label: string; end?: boolean; name?: string; children?: ReactNode }) {
  return (
    <NavLink to={to} className={link} end={end} aria-label={name}>
      <Icon className="size-4 shrink-0" aria-hidden="true" />
      {label}
      {children}
    </NavLink>
  )
}

function Group({ children }: { children: string }) {
  return <p className="m-0 px-2 pt-4 pb-1 text-xs tracking-wide text-sidebar-foreground/70 uppercase">{children}</p>
}

export function Layout() {
  const me = useMe()
  const navigate = useNavigate()
  // On a phone the menu is closed until asked for, and closes once a page is chosen.
  const [open, setOpen] = useState(false)
  const { pathname } = useLocation()
  useEffect(() => setOpen(false), [pathname])
  const approver = me.role === 'admin' || me.role === 'engineer'
  // Admins and engineers see how many requests are waiting for them. A failed check just hides the number.
  const waiting = useLoad(async (s) => (approver ? (await api<RequestRecord[]>(waitingPath, { signal: s })).filter((r) => r.requested_by !== me.email).length : 0), [me.role], () => 20000)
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
  return (
    <div className="min-h-screen lg:flex">
      <a className="sr-only" href="#main">Skip to content</a>
      <div className="bg-sidebar text-sidebar-foreground [&_:focus-visible]:outline-sidebar-ring lg:sticky lg:top-0 lg:h-screen lg:w-52 lg:shrink-0 lg:overflow-y-auto">
        <div className="flex items-center justify-between px-3 py-3">
          <NavLink to="/" className="flex items-center gap-2 px-1 text-lg font-semibold text-sidebar-accent-foreground no-underline" end>
            <Mark className="[&_rect]:fill-current" /> Plinth
          </NavLink>
          <Button variant="ghost" size="sm" className="hover:bg-sidebar-accent hover:text-sidebar-accent-foreground lg:hidden" aria-expanded={open} aria-controls="menu" onClick={() => setOpen(!open)}>
            <Menu aria-hidden="true" /> Menu
          </Button>
        </div>
        <nav id="menu" className={`${open ? 'block' : 'hidden'} px-3 pb-4 lg:block`} aria-label="Main">
          <Item to="/" icon={List} label="Requests" end />
          <Item to="/new" icon={Plus} label="New request" />
          <Item to="/applications" icon={Users} label="Applications" />
          {approver && (
            <>
              <Group>Operate</Group>
              <Item to="/admin/approvals" icon={CircleCheck} label="Approvals" name={count > 0 ? `Approvals, ${count} waiting for you` : 'Approvals'}>
                {count > 0 && <Badge className="ml-auto" aria-hidden="true">{count}</Badge>}
              </Item>
            </>
          )}
          {me.role === 'admin' && (
            <>
              <Group>Configure</Group>
              <Item to="/admin/integrations" icon={Plug} label="Integrations" />
              <Item to="/admin/service-bundles" icon={LayoutTemplate} label="Service bundles" />
              <Item to="/admin/tiers" icon={Gauge} label="Quota tiers" />
              <Group>Administer</Group>
              <Item to="/admin/users" icon={UserRound} label="Users" />
              <Item to="/admin/api-keys" icon={KeyRound} label="API keys" />
              <Item to="/admin/sign-in" icon={Lock} label="Sign-in" />
              <Item to="/admin/notifications" icon={Bell} label="Notifications" />
              <Item to="/admin/audit" icon={History} label="Audit log" />
            </>
          )}
        </nav>
      </div>
      <div className="min-w-0 flex-1">
        <header className="flex flex-wrap items-center justify-end gap-2.5 border-b px-4 py-2 text-sm text-muted-foreground">
          <span className="hidden sm:inline">{me.email}</span>
          {me.role === 'admin' && <Badge variant="secondary">admin</Badge>}
          {me.role === 'engineer' && <Badge variant="secondary">engineer</Badge>}
          {me.auth_source === 'local' && (
            <Button asChild variant="ghost" size="sm">
              <NavLink to="/account/password" className="no-underline">Change password</NavLink>
            </Button>
          )}
          <Button variant="ghost" size="sm" onClick={leave}>Sign out</Button>
        </header>
        <main id="main" className="mx-auto max-w-[1080px] px-4 pt-7 pb-16">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
