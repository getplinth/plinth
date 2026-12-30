import { useCallback, useState, type FormEvent } from 'react'
import { api } from '../api'
import { Banner, ConfirmButton, ErrorBanner, Field, pageHead, pageSub } from '../components'
import { useAction, useLoad } from '../hooks'
import { sentence } from '../lib/format'
import type { QuotaTier, Resources } from '../types'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Input } from '@/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { stacked, sub } from '../table-styles'

const blank = (): QuotaTier => ({
  pods: 10,
  requests: { cpu: '', memory: '' },
  limits: { cpu: '', memory: '' },
  limitRange: { min: { cpu: '', memory: '' }, max: { cpu: '', memory: '' }, default: { cpu: '', memory: '' }, defaultRequest: { cpu: '', memory: '' } },
})

function Pair({ id, label, hint, value, onChange }: { id: string; label: string; hint?: string; value: Resources; onChange: (r: Resources) => void }) {
  return (
    <div className="grid gap-x-3.5 sm:grid-cols-[repeat(auto-fit,minmax(210px,1fr))]">
      <Field id={`${id}-cpu`} label={`${label}: CPU`} hint={hint}>
        <Input id={`${id}-cpu`} type="text" autoComplete="off" value={value.cpu} placeholder="500m" onChange={(e) => onChange({ ...value, cpu: e.target.value })} />
      </Field>
      <Field id={`${id}-mem`} label={`${label}: memory`}>
        <Input id={`${id}-mem`} type="text" autoComplete="off" value={value.memory} placeholder="512Mi" onChange={(e) => onChange({ ...value, memory: e.target.value })} />
      </Field>
    </div>
  )
}

function Editor({ name: existing, initial, onDone, onCancel }: { name?: string; initial?: QuotaTier; onDone: () => void; onCancel: () => void }) {
  const [name, setName] = useState(existing ?? '')
  const [t, setT] = useState<QuotaTier>(initial ?? blank())
  const [tried, setTried] = useState(false)
  const lr = t.limitRange
  const sendFn = useCallback(async () => {
    await api(`/quota-tiers/${name.trim()}`, { method: 'PUT', body: { ...t, pods: Number(t.pods) } })
    onDone()
  }, [name, t, onDone])
  const save = useAction(sendFn)

  const nameProblem = !name.trim() ? 'Enter a name.' : !/^[a-z0-9][a-z0-9-]{0,30}$/.test(name.trim()) ? 'Use lowercase letters, numbers and dashes, up to 31 characters.' : undefined
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (!nameProblem) await save.run()
  }
  return (
    <form className="mb-4" onSubmit={submit} noValidate>
    <Card>
    <CardHeader>
      <CardTitle role="heading" aria-level={2}>{existing ? `Edit ${existing}` : 'New quota tier'}</CardTitle>
    </CardHeader>
    <CardContent>
      <p className="mb-3 text-sm text-muted-foreground">
        A tier applies to projects requested from now on. Namespaces that already exist keep what they have until a request for them runs again.
      </p>
      <ErrorBanner message={save.error} details={save.details} />
      <div className="grid gap-x-3.5 sm:grid-cols-[repeat(auto-fit,minmax(210px,1fr))]">
        <Field id="tier-name" label="Name" error={tried ? nameProblem : undefined} hint={existing ? 'A tier cannot be renamed.' : 'What developers choose as the size of a project.'}>
          <Input id="tier-name" type="text" autoComplete="off" value={name} disabled={!!existing} onChange={(e) => setName(e.target.value)} placeholder="platinum" />
        </Field>
        <Field id="tier-pods" label="Pods" hint="Most pods in a namespace.">
          <Input id="tier-pods" type="number" min={1} value={t.pods} onChange={(e) => setT({ ...t, pods: e.target.value === '' ? 0 : Number(e.target.value) })} />
        </Field>
      </div>
      <h3 className="mb-2 text-sm font-semibold">Whole namespace</h3>
      <Pair id="tier-req" label="Requests" hint="Quantities such as 500m, 2 or 512Mi." value={t.requests} onChange={(requests) => setT({ ...t, requests })} />
      <Pair id="tier-lim" label="Limits" value={t.limits} onChange={(limits) => setT({ ...t, limits })} />
      <h3 className="mb-2 text-sm font-semibold">Each container</h3>
      <Pair id="tier-min" label="Smallest allowed" value={lr.min} onChange={(min) => setT({ ...t, limitRange: { ...lr, min } })} />
      <Pair id="tier-max" label="Largest allowed" value={lr.max} onChange={(max) => setT({ ...t, limitRange: { ...lr, max } })} />
      <Pair id="tier-dreq" label="Default request" value={lr.defaultRequest} onChange={(defaultRequest) => setT({ ...t, limitRange: { ...lr, defaultRequest } })} />
      <Pair id="tier-def" label="Default limit" value={lr.default} onChange={(d) => setT({ ...t, limitRange: { ...lr, default: d } })} />
      <div className="flex flex-wrap items-center gap-2">
        <Button disabled={save.busy}>{save.busy ? 'Saving…' : 'Save tier'}</Button>
        <Button type="button" variant="outline" onClick={onCancel}>Cancel</Button>
      </div>
      </CardContent>
      </Card>
    </form>
  )
}

function Row({ name, t, onEdit, onChanged }: { name: string; t: QuotaTier; onEdit: () => void; onChanged: () => void }) {
  const delFn = useCallback(async () => {
    await api(`/quota-tiers/${name}`, { method: 'DELETE' })
    onChanged()
  }, [name, onChanged])
  const del = useAction(delFn)
  return (
    <TableRow className={stacked.row}>
      <TableCell className={stacked.cell} data-label="Tier"><span className="font-semibold">{name}</span>{name === 'bronze' && <div className={sub}>default</div>}</TableCell>
      <TableCell className={stacked.cell} data-label="Pods">{t.pods}</TableCell>
      <TableCell className={stacked.cell} data-label="Requests">{t.requests.cpu} CPU, {t.requests.memory}</TableCell>
      <TableCell className={stacked.cell} data-label="Limits">{t.limits.cpu} CPU, {t.limits.memory}</TableCell>
      <TableCell className={stacked.cell} data-label="Per container">up to {t.limitRange.max.cpu} CPU, {t.limitRange.max.memory}</TableCell>
      <TableCell className={stacked.cell} data-label="Actions">
        <Button variant="outline" size="sm" onClick={onEdit}>Edit</Button>{' '}
        {name !== 'bronze' && <ConfirmButton label="Delete" confirmLabel="Confirm delete" disabled={del.busy} onConfirm={() => void del.run()} />}
        {del.error && <p className="mt-1.5 mb-0 text-sm font-medium text-destructive" role="alert">{sentence(del.error)}</p>}
      </TableCell>
    </TableRow>
  )
}

export function TiersPage() {
  const tiers = useLoad((s) => api<Record<string, QuotaTier>>('/quota-tiers', { signal: s }), [])
  const [editing, setEditing] = useState<string | 'new' | null>(null)
  const done = () => {
    setEditing(null)
    tiers.reload()
  }
  const names = Object.keys(tiers.data ?? {}).sort()
  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Quota tiers</h1>
          <p className={pageSub}>The sizes developers choose for a project: how much a namespace may use, and what each container gets by default.</p>
        </div>
        {!editing && <Button onClick={() => setEditing('new')}>New tier</Button>}
      </div>
      {tiers.error && <Banner title="Could not load the tiers.">{' '}{tiers.error}</Banner>}
      {editing && (
        <Editor
          key={editing}
          name={editing === 'new' ? undefined : editing}
          initial={editing === 'new' ? undefined : tiers.data?.[editing]}
          onDone={done}
          onCancel={() => setEditing(null)}
        />
      )}
      {tiers.data && (
        <Card className={stacked.card}>
          <Table className={stacked.table}>
            <TableHeader className={stacked.header}>
              <TableRow className={stacked.row}><TableHead scope="col" className={stacked.head}>Tier</TableHead><TableHead scope="col" className={stacked.head}>Pods</TableHead><TableHead scope="col" className={stacked.head}>Requests</TableHead><TableHead scope="col" className={stacked.head}>Limits</TableHead><TableHead scope="col" className={stacked.head}>Per container</TableHead><TableHead scope="col" className={stacked.head}>Actions</TableHead></TableRow>
            </TableHeader>
            <TableBody className={stacked.body}>
              {names.map((n) => <Row key={n} name={n} t={tiers.data![n]!} onEdit={() => setEditing(n)} onChanged={tiers.reload} />)}
            </TableBody>
          </Table>
        </Card>
      )}
    </>
  )
}
