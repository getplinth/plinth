import { useCallback, useState, type FormEvent } from 'react'
import { api } from '../api'
import { Banner, ConfirmButton, ErrorBanner, Field, pageHead, pageSub } from '../components'
import { useAction, useLoad } from '../hooks'
import { fullTime, relativeTime, sentence } from '../lib/format'
import { useMe } from '../session'
import type { LocalAccount, Role } from '../types'
import { Badge } from '@/ui/badge'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Input } from '@/ui/input'
import { NativeSelect, NativeSelectOption } from '@/ui/native-select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { stacked, sub } from '../table-styles'

/** A password shown once. Plinth keeps only a hash, so it cannot be shown again. */
function OneTimePassword({ username, password, onClose }: { username: string; password: string; onClose: () => void }) {
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(password)
      setCopied(true)
    } catch {
      /* select-all on the text still works */
    }
  }
  return (
    <Banner kind="warn" title={`Password for ${username}`}>
      <p>Give this to them now. It is shown only once, and they must choose their own at first sign-in.</p>
      <div className="my-2 flex flex-wrap items-center gap-2.5 rounded-lg border bg-muted px-3 py-2.5">
        <code className="text-base tracking-wider select-all">{password}</code>
        <Button type="button" variant="outline" size="sm" onClick={() => void copy()}>{copied ? 'Copied' : 'Copy'}</Button>
        <Button type="button" variant="ghost" size="sm" onClick={onClose}>Done</Button>
      </div>
    </Banner>
  )
}

function CreateForm({ onDone, onCancel }: { onDone: (a: LocalAccount) => void; onCancel: () => void }) {
  const [username, setUsername] = useState('')
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<Role>('user')
  const [password, setPassword] = useState('')
  const [tried, setTried] = useState(false)
  const sendFn = useCallback(async () => {
    const a = await api<LocalAccount>('/local-users', {
      method: 'POST',
      body: { username: username.trim(), email: email.trim() || undefined, role, password: password || undefined },
    })
    onDone(a)
  }, [username, email, role, password, onDone])
  const save = useAction(sendFn)
  const nameProblem = !username.trim() ? 'Enter a username.' : !/^[a-zA-Z0-9][a-zA-Z0-9._@-]{1,62}$/.test(username.trim()) ? 'Use 2 to 63 letters, digits, dots, dashes, underscores or @.' : undefined
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (!nameProblem) await save.run()
  }
  return (
    <form className="mb-4" onSubmit={submit} noValidate>
    <Card>
    <CardHeader>
      <CardTitle role="heading" aria-level={2}>New user</CardTitle>
    </CardHeader>
    <CardContent>
      <ErrorBanner message={save.error} details={save.details} />
      <div className="grid gap-x-3.5 sm:grid-cols-[repeat(auto-fit,minmax(210px,1fr))]">
        <Field id="lu-name" label="Username" error={tried ? nameProblem : undefined}>
          <Input id="lu-name" type="text" autoComplete="off" autoCapitalize="none" spellCheck={false} value={username} onChange={(e) => setUsername(e.target.value)} />
        </Field>
        <Field id="lu-email" label="E-mail address" optional hint="Requests made for this address are shown to this account.">
          <Input id="lu-email" type="text" inputMode="email" autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)} />
        </Field>
        <Field id="lu-role" label="Role">
          <NativeSelect className="w-full" id="lu-role" value={role} onChange={(e) => setRole(e.target.value as Role)}>
            <NativeSelectOption value="user">Developer</NativeSelectOption>
            <NativeSelectOption value="engineer">Platform Engineer</NativeSelectOption>
            <NativeSelectOption value="admin">Platform Admin</NativeSelectOption>
          </NativeSelect>
        </Field>
      </div>
      <Field id="lu-password" label="Password" optional hint="Leave empty and Plinth makes one. Either way they must change it at first sign-in.">
        <Input id="lu-password" type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} />
      </Field>
      <div className="flex flex-wrap items-center gap-2">
        <Button disabled={save.busy}>{save.busy ? 'Creating…' : 'Create user'}</Button>
        <Button type="button" variant="outline" onClick={onCancel}>Cancel</Button>
      </div>
      </CardContent>
      </Card>
    </form>
  )
}

function Row({ a, self, onChanged, onSecret }: { a: LocalAccount; self: boolean; onChanged: () => void; onSecret: (name: string, pw: string) => void }) {
  const patchFn = useCallback(
    async (body: Record<string, unknown>) => {
      await api(`/local-users/${a.id}`, { method: 'PUT', body })
      onChanged()
    },
    [a.id, onChanged],
  )
  const patch = useAction(patchFn)
  const resetFn = useCallback(async () => {
    const r = await api<{ temporary_password?: string }>(`/local-users/${a.id}/reset-password`, { method: 'POST' })
    if (r.temporary_password) onSecret(a.username, r.temporary_password)
    onChanged()
  }, [a.id, a.username, onChanged, onSecret])
  const reset = useAction(resetFn)
  const delFn = useCallback(async () => {
    await api(`/local-users/${a.id}`, { method: 'DELETE' })
    onChanged()
  }, [a.id, onChanged])
  const del = useAction(delFn)
  const problem = patch.error ?? reset.error ?? del.error

  return (
    <TableRow className={stacked.row}>
      <TableCell className={stacked.cell} data-label="User">
        <span className="font-semibold">{a.username}</span> {self && <span className="text-muted-foreground">(you)</span>}
        {a.email !== a.username && <div className={sub}>{a.email}</div>}
      </TableCell>
      <TableCell className={stacked.cell} data-label="Role">
        <NativeSelect aria-label={`Role of ${a.username}`} value={a.role} disabled={self || patch.busy} onChange={(e) => void patch.run({ role: e.target.value })}>
          <NativeSelectOption value="user">Developer</NativeSelectOption>
          <NativeSelectOption value="engineer">Platform Engineer</NativeSelectOption>
          <NativeSelectOption value="admin">Platform Admin</NativeSelectOption>
        </NativeSelect>
      </TableCell>
      <TableCell className={stacked.cell} data-label="Status">
        {a.disabled ? <Badge variant="outline">disabled</Badge> : a.locked_until ? <Badge variant="outline" title={fullTime(a.locked_until)}>locked</Badge> : <Badge variant="secondary">active</Badge>}
        {a.must_change_password && <div className={sub}>must choose a new password</div>}
        <div className={sub} title={a.last_login ? fullTime(a.last_login) : undefined}>{a.last_login ? `signed in ${relativeTime(a.last_login)}` : 'never signed in'}</div>
      </TableCell>
      <TableCell className={stacked.cell} data-label="Actions">
        {!self && (
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="outline" size="sm" disabled={patch.busy} onClick={() => void patch.run({ disabled: !a.disabled })}>{a.disabled ? 'Enable' : 'Disable'}</Button>
            <ConfirmButton label="Reset password" confirmLabel="Confirm reset" disabled={reset.busy} onConfirm={() => void reset.run()} />
            <ConfirmButton label="Delete" confirmLabel="Confirm delete" disabled={del.busy} onConfirm={() => void del.run()} />
          </div>
        )}
        {problem && <p className="mt-1.5 mb-0 text-sm font-medium text-destructive" role="alert">{sentence(problem)}</p>}
      </TableCell>
    </TableRow>
  )
}

export function LocalUsersPage() {
  const me = useMe()
  const list = useLoad((s) => api<LocalAccount[]>('/local-users', { signal: s }), [])
  const [adding, setAdding] = useState(false)
  const [secret, setSecret] = useState<{ username: string; password: string }>()
  const showSecret = useCallback((username: string, password: string) => setSecret({ username, password }), [])
  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Users</h1>
          <p className={pageSub}>People who sign in to Plinth with a password. People who sign in through an identity provider are not listed here: they appear when they first sign in.</p>
        </div>
        {!adding && <Button onClick={() => setAdding(true)}>New user</Button>}
      </div>
      {list.error && <Banner title="Could not load the users.">{' '}{list.error}</Banner>}
      {secret && <OneTimePassword username={secret.username} password={secret.password} onClose={() => setSecret(undefined)} />}
      {adding && (
        <CreateForm
          onCancel={() => setAdding(false)}
          onDone={(a) => {
            setAdding(false)
            if (a.temporary_password) setSecret({ username: a.username, password: a.temporary_password })
            list.reload()
          }}
        />
      )}
      {list.data && (
        <Card className={stacked.card}>
          <Table className={stacked.table}>
            <TableHeader className={stacked.header}>
              <TableRow className={stacked.row}><TableHead scope="col" className={stacked.head}>User</TableHead><TableHead scope="col" className={stacked.head}>Role</TableHead><TableHead scope="col" className={stacked.head}>Status</TableHead><TableHead scope="col" className={stacked.head}>Actions</TableHead></TableRow>
            </TableHeader>
            <TableBody className={stacked.body}>
              {list.data.map((a) => <Row key={a.id} a={a} self={a.id === me.id} onChanged={list.reload} onSecret={showSecret} />)}
            </TableBody>
          </Table>
        </Card>
      )}
    </>
  )
}
