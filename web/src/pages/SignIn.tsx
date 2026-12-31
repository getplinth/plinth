import { useCallback, useState, type FormEvent } from 'react'
import { api } from '../api'
import { Banner, CheckRow, ConfirmButton, Empty, ErrorBanner, Field, pageHead, pageSub } from '../components'
import { useAction, useLoad } from '../hooks'
import { sentence } from '../lib/format'
import type { AuthSettings, OidcProvider } from '../types'
import { Badge } from '@/ui/badge'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Input } from '@/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { Checkbox } from '@/ui/checkbox'
import { Label } from '@/ui/label'
import { stacked, sub } from '../table-styles'

const blank = (): OidcProvider => ({
  id: '', name: '', display_name: '', issuer: '', client_id: '', scopes: 'openid profile email groups', groups_claim: 'groups',
  admin_group: '', engineer_group: '', trust_unverified_email: false, enabled: true, read_only: false,
})

function Editor({ existing, onDone, onCancel }: { existing?: OidcProvider; onDone: () => void; onCancel: () => void }) {
  const [f, setF] = useState<OidcProvider>(existing ?? blank())
  const [tried, setTried] = useState(false)
  const callback = `${window.location.origin}/callback`
  const set = <K extends keyof OidcProvider>(k: K, v: OidcProvider[K]) => setF((cur) => ({ ...cur, [k]: v }))

  const sendFn = useCallback(async () => {
    const body = {
      name: f.name.trim(), display_name: f.display_name.trim(), issuer: f.issuer.trim(), client_id: f.client_id.trim(),
      scopes: f.scopes.trim(), groups_claim: f.groups_claim.trim(), admin_group: f.admin_group.trim(), engineer_group: f.engineer_group.trim(),
      trust_unverified_email: f.trust_unverified_email, enabled: f.enabled,
    }
    if (existing) await api(`/oidc-providers/${existing.id}`, { method: 'PUT', body })
    else await api('/oidc-providers', { method: 'POST', body })
    onDone()
  }, [f, existing, onDone])
  const save = useAction(sendFn)

  const problems = {
    name: !f.name.trim() ? 'Enter a short name.' : !/^[a-z0-9][a-z0-9-]{0,30}$/.test(f.name.trim()) ? 'Use lowercase letters, numbers and dashes.' : undefined,
    display: !f.display_name.trim() ? 'Enter the name people will see on the sign-in page.' : undefined,
    issuer: !/^https?:\/\/[^/\s]+/.test(f.issuer.trim()) ? 'Enter the issuer address, for example https://login.example.com/realms/plinth.' : undefined,
    client: !f.client_id.trim() ? 'Enter the client id registered for Plinth.' : undefined,
  }
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if ((!existing && problems.name) || problems.display || problems.issuer || problems.client) return
    await save.run()
  }

  return (
    <form className="mb-4" onSubmit={submit} noValidate>
    <Card>
    <CardHeader>
      <CardTitle role="heading" aria-level={2}>{existing ? `Edit ${existing.display_name}` : 'Add an identity provider'}</CardTitle>
    </CardHeader>
    <CardContent>
      <p className="mb-3 text-sm text-muted-foreground">
        Any OpenID Connect provider works (Keycloak, Microsoft Entra ID, Okta, Auth0, Google Workspace and others). At the provider, register Plinth as a
        <b> public client</b> (a single-page app using the authorization code flow with PKCE) with the redirect address <code>{callback}</code>. Plinth contacts the issuer when you save.
      </p>
      <ErrorBanner message={save.error} details={save.details} />
      <div className="grid gap-x-3.5 sm:grid-cols-[repeat(auto-fit,minmax(210px,1fr))]">
        <Field id="p-name" label="Short name" error={tried && !existing ? problems.name : undefined} hint={existing ? 'A name cannot be changed.' : 'Used internally, for example company-sso.'}>
          <Input id="p-name" type="text" autoComplete="off" value={f.name} disabled={!!existing} onChange={(e) => set('name', e.target.value)} />
        </Field>
        <Field id="p-display" label="Shown on the sign-in page" error={tried ? problems.display : undefined}>
          <Input id="p-display" type="text" autoComplete="off" value={f.display_name} onChange={(e) => set('display_name', e.target.value)} placeholder="Company SSO" />
        </Field>
      </div>
      <div className="grid gap-x-3.5 sm:grid-cols-[repeat(auto-fit,minmax(210px,1fr))]">
        <Field id="p-issuer" label="Issuer address" error={tried ? problems.issuer : undefined} hint="Must use https. Plinth looks for /.well-known/openid-configuration below it.">
          <Input id="p-issuer" type="text" autoComplete="off" spellCheck={false} value={f.issuer} onChange={(e) => set('issuer', e.target.value)} placeholder="https://login.example.com/realms/plinth" />
        </Field>
        <Field id="p-client" label="Client id" error={tried ? problems.client : undefined}>
          <Input id="p-client" type="text" autoComplete="off" spellCheck={false} value={f.client_id} onChange={(e) => set('client_id', e.target.value)} />
        </Field>
      </div>
      <div className="grid gap-x-3.5 sm:grid-cols-[repeat(auto-fit,minmax(210px,1fr))]">
        <Field id="p-admin" label="Administrator group" optional hint="Members of this group are administrators. Others are ordinary users.">
          <Input id="p-admin" type="text" autoComplete="off" value={f.admin_group} onChange={(e) => set('admin_group', e.target.value)} placeholder="plinth-admins" />
        </Field>
        <Field id="p-engineer" label="Engineer group" optional hint="Members of this group are platform engineers. Administrators stay administrators.">
          <Input id="p-engineer" type="text" autoComplete="off" value={f.engineer_group} onChange={(e) => set('engineer_group', e.target.value)} placeholder="platform-engineers" />
        </Field>
        <Field id="p-groups" label="Groups claim" hint="The token claim that lists a person's groups.">
          <Input id="p-groups" type="text" autoComplete="off" value={f.groups_claim} onChange={(e) => set('groups_claim', e.target.value)} />
        </Field>
        <Field id="p-scopes" label="Scopes" hint="Separated by spaces. Must include openid.">
          <Input id="p-scopes" type="text" autoComplete="off" value={f.scopes} onChange={(e) => set('scopes', e.target.value)} />
        </Field>
      </div>
      <CheckRow id="p-trust" checked={f.trust_unverified_email} onChange={(on) => set('trust_unverified_email', on)} title="Trust e-mail addresses this provider did not verify">
        Only if people cannot choose an address they do not own (a company directory). Requests made for a developer are matched by e-mail address.
      </CheckRow>
      <CheckRow id="p-enabled" checked={f.enabled} onChange={(on) => set('enabled', on)} title="Offer it on the sign-in page" />
      <div className="flex flex-wrap items-center gap-2">
        <Button disabled={save.busy}>{save.busy ? 'Checking the provider…' : 'Save provider'}</Button>
        <Button type="button" variant="outline" onClick={onCancel}>Cancel</Button>
      </div>
      </CardContent>
      </Card>
    </form>
  )
}

function ProviderRow({ p, onEdit, onChanged }: { p: OidcProvider; onEdit: () => void; onChanged: () => void }) {
  const delFn = useCallback(async () => {
    await api(`/oidc-providers/${p.id}`, { method: 'DELETE' })
    onChanged()
  }, [p.id, onChanged])
  const del = useAction(delFn)
  return (
    <TableRow className={stacked.row}>
      <TableCell className={stacked.cell} data-label="Provider">
        <span className="font-semibold">{p.display_name}</span>
        <div className={`${sub} font-mono break-all`}>{p.issuer}</div>
      </TableCell>
      <TableCell className={`${stacked.cell} font-mono break-all`} data-label="Client id">{p.client_id}</TableCell>
      <TableCell className={stacked.cell} data-label="Administrators">{p.admin_group ? <span className="font-mono text-[0.86em]">{p.admin_group}</span> : <span className="text-muted-foreground">nobody</span>}</TableCell>
      <TableCell className={stacked.cell} data-label="Engineers">{p.engineer_group ? <span className="font-mono text-[0.86em]">{p.engineer_group}</span> : <span className="text-muted-foreground">nobody</span>}</TableCell>
      <TableCell className={stacked.cell} data-label="Status">
        {p.enabled ? <Badge variant="secondary">offered</Badge> : <Badge variant="outline">off</Badge>}
        {p.read_only && <div className={sub}>set in the environment</div>}
      </TableCell>
      <TableCell className={stacked.cell} data-label="Actions">
        {!p.read_only && (
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="outline" size="sm" onClick={onEdit}>Edit</Button>
            <ConfirmButton label="Delete" confirmLabel="Confirm delete" disabled={del.busy} onConfirm={() => void del.run()} />
          </div>
        )}
        {del.error && <p className="mt-1.5 mb-0 text-sm font-medium text-destructive" role="alert">{sentence(del.error)}</p>}
      </TableCell>
    </TableRow>
  )
}

export function SignInPage() {
  const providers = useLoad((s) => api<OidcProvider[]>('/oidc-providers', { signal: s }), [])
  const settings = useLoad((s) => api<AuthSettings>('/auth-settings', { signal: s }), [])
  const [editing, setEditing] = useState<string | 'new' | null>(null)
  const done = () => {
    setEditing(null)
    providers.reload()
  }
  const toggleFn = useCallback(
    async (on: boolean) => {
      await api('/auth-settings', { method: 'PUT', body: { local_login_enabled: on } })
      settings.reload()
    },
    [settings],
  )
  const toggle = useAction(toggleFn)
  const local = settings.data?.local_login_enabled ?? true
  const list = providers.data ?? []

  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Sign-in</h1>
          <p className={pageSub}>How people prove who they are: a password kept by Plinth, an identity provider such as your company's single sign-on, or both.</p>
        </div>
        {!editing && <Button onClick={() => setEditing('new')}>Add a provider</Button>}
      </div>

      <Card className="mb-4">
        <CardContent>
        <div className="flex items-start justify-between gap-3.5">
          <div>
            <h2>Password sign-in</h2>
            <p className="text-sm text-muted-foreground">People with an account under <b>Users</b> sign in with a username and password. Turn it off once an identity provider works and an administrator has signed in with it.</p>
            {settings.data?.forced && <p className="text-sm text-muted-foreground">It is kept on by <code>PLINTH_FORCE_LOCAL_LOGIN</code> whatever you choose here.</p>}
          </div>
          <div className="flex items-center gap-2">
            <Checkbox id="local-on" role="switch" checked={local} disabled={toggle.busy || !settings.data} onCheckedChange={(v) => void toggle.run(v === true)} />
            <Label htmlFor="local-on">{local ? 'On' : 'Off'}</Label>
          </div>
        </div>
        {toggle.error && <p className="mt-1.5 mb-0 text-sm font-medium text-destructive" role="alert">{sentence(toggle.error)}</p>}
        </CardContent>
      </Card>

      {providers.error && <Banner title="Could not load the providers.">{' '}{providers.error}</Banner>}
      {editing && (
        <Editor key={editing} existing={editing === 'new' ? undefined : list.find((p) => p.id === editing)} onDone={done} onCancel={() => setEditing(null)} />
      )}
      {providers.data && list.length === 0 && !editing && (
        <Empty title="No identity provider yet">
          <p>Everyone signs in with a password. Add your company's single sign-on so people can use their usual account.</p></Empty>
      )}
      {list.length > 0 && (
        <Card className={stacked.card}>
          <Table className={stacked.table}>
            <TableHeader className={stacked.header}>
              <TableRow className={stacked.row}><TableHead scope="col" className={stacked.head}>Provider</TableHead><TableHead scope="col" className={stacked.head}>Client id</TableHead><TableHead scope="col" className={stacked.head}>Administrators</TableHead><TableHead scope="col" className={stacked.head}>Engineers</TableHead><TableHead scope="col" className={stacked.head}>Status</TableHead><TableHead scope="col" className={stacked.head}>Actions</TableHead></TableRow>
            </TableHeader>
            <TableBody className={stacked.body}>
              {list.map((p) => <ProviderRow key={p.id} p={p} onEdit={() => setEditing(p.id)} onChanged={providers.reload} />)}
            </TableBody>
          </Table>
        </Card>
      )}
    </>
  )
}
