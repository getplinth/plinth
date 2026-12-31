import { useCallback, useState, type FormEvent } from 'react'
import { api } from '../api'
import { Banner, ConfirmButton, ErrorBanner, Field, pageHead, pageSub } from '../components'
import { useAction, useLoad } from '../hooks'
import { fullTime, relativeTime, sentence } from '../lib/format'
import type { ApiKey } from '../types'
import { Badge } from '@/ui/badge'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Input } from '@/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { stacked, sub } from '../table-styles'

const DAY = 24 * 60 * 60 * 1000
/** A date in UTC as YYYY-MM-DD, the form the server takes. */
const isoDay = (t: number) => new Date(t).toISOString().slice(0, 10)

/** The key, shown once. Plinth keeps only a hash, so it cannot be shown again. */
function OneTimeKey({ name, value, onClose }: { name: string; value: string; onClose: () => void }) {
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
    } catch {
      /* select-all on the text still works */
    }
  }
  return (
    <Banner kind="warn" title={`API key “${name}”`}>
      <p>Copy it now and give it to the system that will use it. It is shown only once.</p>
      <div className="my-2 flex flex-wrap items-center gap-2.5 rounded-lg border bg-muted px-3 py-2.5">
        <code className="text-base break-all select-all">{value}</code>
        <Button type="button" variant="outline" size="sm" onClick={() => void copy()}>{copied ? 'Copied' : 'Copy'}</Button>
        <Button type="button" variant="ghost" size="sm" onClick={onClose}>Done</Button>
      </div>
    </Banner>
  )
}

function CreateForm({ onDone, onCancel }: { onDone: (k: ApiKey) => void; onCancel: () => void }) {
  const [name, setName] = useState('')
  const [expires, setExpires] = useState(() => isoDay(Date.now() + 90 * DAY))
  const [tried, setTried] = useState(false)
  const send = useCallback(async () => {
    onDone(await api<ApiKey>('/api-keys', { method: 'POST', body: { name: name.trim(), expires_on: expires } }))
  }, [name, expires, onDone])
  const save = useAction(send)
  const nameProblem = !name.trim() ? 'Enter a name.' : !/^[a-z0-9][a-z0-9-]{0,39}$/.test(name.trim()) ? 'Use lowercase letters, numbers and dashes.' : undefined
  const dateProblem = !expires ? 'Choose a date.' : expires < isoDay(Date.now()) ? 'Choose a date that has not passed.' : undefined
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (!nameProblem && !dateProblem) await save.run()
  }
  return (
    <form className="mb-4" onSubmit={submit} noValidate>
      <Card>
        <CardHeader>
          <CardTitle role="heading" aria-level={2}>New API key</CardTitle>
        </CardHeader>
        <CardContent>
          <ErrorBanner message={save.error} details={save.details} />
          <div className="grid gap-x-3.5 sm:grid-cols-2">
            <Field id="ak-name" label="Name" error={tried ? nameProblem : undefined} hint="The system that will use it. It appears in the audit log and cannot be reused.">
              <Input id="ak-name" type="text" autoComplete="off" autoCapitalize="none" spellCheck={false} placeholder="ticketing" value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <Field id="ak-expires" label="Last day it works" error={tried ? dateProblem : undefined} hint="UTC. 90 days from today unless you change it.">
              <Input id="ak-expires" type="date" min={isoDay(Date.now())} value={expires} onChange={(e) => setExpires(e.target.value)} />
            </Field>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button disabled={save.busy}>{save.busy ? 'Creating…' : 'Create key'}</Button>
            <Button type="button" variant="outline" onClick={onCancel}>Cancel</Button>
          </div>
        </CardContent>
      </Card>
    </form>
  )
}

function Row({ k, onChanged }: { k: ApiKey; onChanged: () => void }) {
  const revokeFn = useCallback(async () => {
    await api(`/api-keys/${k.id}`, { method: 'DELETE' })
    onChanged()
  }, [k.id, onChanged])
  const revoke = useAction(revokeFn)
  const expired = new Date(k.expires_at).getTime() <= Date.now()

  return (
    <TableRow className={stacked.row}>
      <TableCell className={stacked.cell} data-label="Name">
        <span className="font-semibold">{k.name}</span>
      </TableCell>
      <TableCell className={stacked.cell} data-label="Status">
        {k.revoked_at ? <Badge variant="outline" title={fullTime(k.revoked_at)}>revoked</Badge> : expired ? <Badge variant="outline">expired</Badge> : <Badge variant="secondary">active</Badge>}
        <div className={sub}>last day {isoDay(new Date(k.expires_at).getTime())}</div>
      </TableCell>
      <TableCell className={stacked.cell} data-label="Last used">
        <span title={k.last_used_at ? fullTime(k.last_used_at) : undefined}>{k.last_used_at ? relativeTime(k.last_used_at) : 'never'}</span>
      </TableCell>
      <TableCell className={stacked.cell} data-label="Actions">
        {!k.revoked_at && <ConfirmButton label="Revoke" confirmLabel="Confirm revoke" disabled={revoke.busy} onConfirm={() => void revoke.run()} />}
        {revoke.error && <p className="mt-1.5 mb-0 text-sm font-medium text-destructive" role="alert">{sentence(revoke.error)}</p>}
      </TableCell>
    </TableRow>
  )
}

export function ApiKeysPage() {
  const list = useLoad((s) => api<ApiKey[]>('/api-keys', { signal: s }), [])
  const [adding, setAdding] = useState(false)
  const [made, setMade] = useState<ApiKey>()
  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>API keys</h1>
          <p className={pageSub}>Keys that let another system, such as a ticketing tool, submit and follow requests. A key cannot approve requests or change settings.</p>
        </div>
        {!adding && <Button onClick={() => setAdding(true)}>New API key</Button>}
      </div>
      {list.error && <Banner title="Could not load the API keys.">{' '}{list.error}</Banner>}
      {made?.key && <OneTimeKey name={made.name} value={made.key} onClose={() => setMade(undefined)} />}
      {adding && (
        <CreateForm
          onCancel={() => setAdding(false)}
          onDone={(k) => {
            setAdding(false)
            setMade(k)
            list.reload()
          }}
        />
      )}
      {list.data && list.data.length > 0 && (
        <Card className={stacked.card}>
          <Table className={stacked.table}>
            <TableHeader className={stacked.header}>
              <TableRow className={stacked.row}><TableHead scope="col" className={stacked.head}>Name</TableHead><TableHead scope="col" className={stacked.head}>Status</TableHead><TableHead scope="col" className={stacked.head}>Last used</TableHead><TableHead scope="col" className={stacked.head}>Actions</TableHead></TableRow>
            </TableHeader>
            <TableBody className={stacked.body}>
              {list.data.map((k) => <Row key={k.id} k={k} onChanged={list.reload} />)}
            </TableBody>
          </Table>
        </Card>
      )}
      {list.data?.length === 0 && !adding && <p className="text-muted-foreground">No API keys yet.</p>}
    </>
  )
}
