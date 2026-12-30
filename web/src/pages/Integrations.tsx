import { useCallback, useMemo, useState, type FormEvent } from 'react'
import { api } from '../api'
import { Banner, ConfirmButton, Empty, ErrorBanner, Field, pageHead, pageSub } from '../components'
import { useAction, useLoad } from '../hooks'
import { driverTitle, fieldsFor, kindLabel, kindOrder, looksSecret } from '../lib/drivers'
import { fullTime, relativeTime } from '../lib/format'
import type { DriverInfo, Integration, IntegrationKind } from '../types'
import { Badge } from '@/ui/badge'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Input } from '@/ui/input'
import { Textarea } from '@/ui/textarea'
import { NativeSelect, NativeSelectOption } from '@/ui/native-select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { stacked, sub } from '../table-styles'

interface Extra {
  key: string
  value: string
}

/** Settings for an integration: the known fields of its driver plus free key/value rows. */
function Settings({
  driver,
  values,
  setValues,
  extras,
  setExtras,
  missing,
}: {
  driver: string
  values: Record<string, string>
  setValues: (v: Record<string, string>) => void
  extras: Extra[]
  setExtras: (e: Extra[]) => void
  missing: string[]
}) {
  const fields = fieldsFor(driver)
  return (
    <>
      {fields.map((f) => (
        <Field
          key={f.key}
          id={`cfg-${f.key}`}
          label={f.label}
          optional={!f.required}
          hint={f.help}
          error={missing.includes(f.key) ? `${f.label} is required.` : undefined}
        >
          {f.multiline ? (
            <Textarea className="font-mono" id={`cfg-${f.key}`} spellCheck={false} value={values[f.key] ?? ''} onChange={(e) => setValues({ ...values, [f.key]: e.target.value })} placeholder={f.placeholder} />
          ) : (
            <Input
              id={`cfg-${f.key}`}
              type={f.secret ? 'password' : 'text'}
              autoComplete={f.secret ? 'new-password' : 'off'}
              spellCheck={false}
              value={values[f.key] ?? ''}
              onChange={(e) => setValues({ ...values, [f.key]: e.target.value })}
              placeholder={f.placeholder}
            />
          )}
        </Field>
      ))}
      <div className="mb-3.5 grid gap-1.5">
        <span className="text-sm font-medium">{fields.length ? 'Other settings' : 'Settings'} <span className="font-normal text-muted-foreground">(optional)</span></span>
        <div className="grid gap-2">
          {extras.map((x, i) => (
            <div className="grid gap-2 min-[860px]:grid-cols-[1fr_1fr_auto]" key={i}>
              <Input type="text" aria-label="Setting name" placeholder="name" value={x.key} onChange={(e) => setExtras(extras.map((y, j) => (j === i ? { ...y, key: e.target.value } : y)))} />
              <Input
                type={looksSecret(x.key) ? 'password' : 'text'}
                autoComplete="off"
                aria-label="Setting value"
                placeholder="value"
                value={x.value}
                onChange={(e) => setExtras(extras.map((y, j) => (j === i ? { ...y, value: e.target.value } : y)))}
              />
              <Button type="button" variant="ghost" size="sm" onClick={() => setExtras(extras.filter((_, j) => j !== i))}>Remove</Button>
            </div>
          ))}
        </div>
        <div>
          <Button type="button" variant="outline" size="sm" onClick={() => setExtras([...extras, { key: '', value: '' }])}>Add a setting</Button>
        </div>
      </div>
    </>
  )
}

function buildConfig(driver: string, values: Record<string, string>, extras: Extra[]) {
  const cfg: Record<string, string> = {}
  for (const [k, v] of Object.entries(values)) if (v.trim() !== '') cfg[k] = v.trim()
  for (const x of extras) if (x.key.trim() && x.value !== '') cfg[x.key.trim()] = x.value
  const missing = fieldsFor(driver).filter((f) => f.required && !cfg[f.key]).map((f) => f.key)
  return { cfg, missing }
}

function CreateForm({ drivers, onDone, onCancel }: { drivers: DriverInfo[]; onDone: () => void; onCancel: () => void }) {
  const [kind, setKind] = useState<IntegrationKind>('gitsource')
  const [driver, setDriver] = useState('')
  const [name, setName] = useState('')
  const [values, setValues] = useState<Record<string, string>>({})
  const [extras, setExtras] = useState<Extra[]>([])
  const [tried, setTried] = useState(false)
  const options = drivers.filter((d) => d.kind === kind)
  const { cfg, missing } = buildConfig(driver, values, extras)

  const send = useCallback(async () => {
    await api('/integrations', { method: 'POST', body: { kind, driver, name: name.trim(), config: cfg } })
    onDone()
  }, [kind, driver, name, cfg, onDone])
  const create = useAction(send)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (!driver || !name.trim() || missing.length > 0) return
    await create.run()
  }

  return (
    <form className="mb-4" onSubmit={submit} noValidate>
    <Card>
    <CardHeader>
      <CardTitle role="heading" aria-level={2}>Add an integration</CardTitle>
    </CardHeader>
    <CardContent>
      <p className="mb-3.5 text-sm text-muted-foreground">
        Settings are encrypted before they are stored and never shown again. Plinth only uses them to set up projects.
      </p>
      <ErrorBanner message={create.error} details={create.details} />
      <div className="grid gap-x-3.5 sm:grid-cols-[repeat(auto-fit,minmax(210px,1fr))]">
        <Field id="kind" label="What kind of system?">
          <NativeSelect className="w-full" id="kind" value={kind} onChange={(e) => { setKind(e.target.value as IntegrationKind); setDriver(''); setValues({}) }}>
            {kindOrder.map((k) => (
              <NativeSelectOption key={k} value={k}>{kindLabel[k]}</NativeSelectOption>
            ))}
          </NativeSelect>
        </Field>
        <Field id="driver" label="Which product?" error={tried && !driver ? 'Choose a product.' : undefined}>
          <NativeSelect className="w-full" id="driver" value={driver} onChange={(e) => { setDriver(e.target.value); setValues({}) }}>
            <NativeSelectOption value="">Choose…</NativeSelectOption>
            {options.map((d) => (
              <NativeSelectOption key={d.driver} value={d.driver}>{driverTitle(d.driver)}</NativeSelectOption>
            ))}
          </NativeSelect>
        </Field>
        <Field id="int-name" label="Name" hint="Service bundles refer to it by this name. Lowercase letters, numbers and dashes." error={tried && !name.trim() ? 'Enter a name.' : undefined}>
          <Input id="int-name" type="text" autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} placeholder="git-main" />
        </Field>
      </div>
      {driver && <Settings driver={driver} values={values} setValues={setValues} extras={extras} setExtras={setExtras} missing={tried ? missing : []} />}
      <div className="flex flex-wrap items-center gap-2">
        <Button disabled={create.busy}>{create.busy ? 'Adding…' : 'Add integration'}</Button>
        <Button type="button" variant="ghost" onClick={onCancel}>Cancel</Button>
      </div>
      </CardContent>
      </Card>
    </form>
  )
}

function ReplaceForm({ item, onDone, onCancel }: { item: Integration; onDone: () => void; onCancel: () => void }) {
  const [values, setValues] = useState<Record<string, string>>({})
  const [extras, setExtras] = useState<Extra[]>([])
  const [tried, setTried] = useState(false)
  const { cfg, missing } = buildConfig(item.driver, values, extras)
  const send = useCallback(async () => {
    await api(`/integrations/${item.name}`, { method: 'PUT', body: { config: cfg } })
    onDone()
  }, [item.name, cfg, onDone])
  const save = useAction(send)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (Object.keys(cfg).length === 0 || missing.length > 0) return
    await save.run()
  }
  return (
    <form className="mb-4" onSubmit={submit} noValidate>
    <Card>
    <CardHeader>
      <CardTitle role="heading" aria-level={2}>Replace settings for {item.name}</CardTitle>
    </CardHeader>
    <CardContent>
      <Banner kind="info" title="Stored values are never shown.">
        {' '}Enter the complete set of settings again. They replace what is stored. Currently set: {item.config_keys.map((k) => <code key={k}>{k} </code>)}
      </Banner>
      <ErrorBanner message={save.error} details={save.details} />
      <Settings driver={item.driver} values={values} setValues={setValues} extras={extras} setExtras={setExtras} missing={tried ? missing : []} />
      <div className="flex flex-wrap items-center gap-2">
        <Button disabled={save.busy}>{save.busy ? 'Saving…' : 'Replace settings'}</Button>
        <Button type="button" variant="ghost" onClick={onCancel}>Cancel</Button>
      </div>
      </CardContent>
      </Card>
    </form>
  )
}

function Row({ item, onChanged }: { item: Integration; onChanged: () => void }) {
  const [result, setResult] = useState<{ ok: boolean; error?: string }>()
  const [editing, setEditing] = useState(false)
  const checkFn = useCallback(async () => setResult(await api<{ ok: boolean; error?: string }>(`/integrations/${item.name}/validate`, { method: 'POST' })), [item.name])
  const check = useAction(checkFn)
  const delFn = useCallback(async () => {
    await api(`/integrations/${item.name}`, { method: 'DELETE' })
    onChanged()
  }, [item.name, onChanged])
  const del = useAction(delFn)

  return (
    <>
      <TableRow className={stacked.row}>
        <TableCell className={stacked.cell} data-label="Name">
          <span className="font-semibold">{item.name}</span>
          <div className={sub}>{item.config_keys.length} settings stored</div>
        </TableCell>
        <TableCell className={stacked.cell} data-label="Product"><Badge variant="outline">{driverTitle(item.driver)}</Badge></TableCell>
        <TableCell className={stacked.cell} data-label="Changed" title={fullTime(item.updated_at)}>{relativeTime(item.updated_at)}</TableCell>
        <TableCell className={stacked.cell} data-label="Actions">
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="outline" size="sm" disabled={check.busy} onClick={() => void check.run()}>{check.busy ? 'Checking…' : 'Check connection'}</Button>
            <Button variant="outline" size="sm" onClick={() => setEditing(true)}>Replace settings</Button>
            <ConfirmButton label="Delete" confirmLabel="Confirm delete" disabled={del.busy} onConfirm={() => void del.run()} />
          </div>
          {result && (
            <p className={result.ok ? 'mt-1.5 mb-0 text-sm text-muted-foreground' : 'mt-1.5 mb-0 text-sm font-medium text-destructive'} role="status">
              {result.ok ? 'Connected. The system accepted these settings.' : `Not connected: ${result.error}`}
            </p>
          )}
          {check.error && <p className="text-sm font-medium text-destructive">{check.error}</p>}
          {del.error && <p className="text-sm font-medium text-destructive">{del.error === 'still referenced by other objects' ? 'A service bundle still uses this integration. Remove it from the service bundle first.' : del.error}</p>}
        </TableCell>
      </TableRow>
      {editing && (
        <TableRow className={stacked.row}>
          <TableCell colSpan={4} className="p-4 whitespace-normal max-[720px]:block">
            <ReplaceForm item={item} onCancel={() => setEditing(false)} onDone={() => { setEditing(false); onChanged() }} />
          </TableCell>
        </TableRow>
      )}
    </>
  )
}

export function IntegrationsPage() {
  const list = useLoad((s) => api<Integration[]>('/integrations', { signal: s }), [])
  const drivers = useLoad((s) => api<DriverInfo[]>('/drivers', { signal: s }), [])
  const [adding, setAdding] = useState(false)
  const grouped = useMemo(() => kindOrder.map((k) => ({ kind: k, items: (list.data ?? []).filter((i) => i.kind === k) })), [list.data])

  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Integrations</h1>
          <p className={pageSub}>The systems Plinth connects to. Service bundles combine them.</p>
        </div>
        {!adding && <Button onClick={() => setAdding(true)}>Add an integration</Button>}
      </div>
      {list.error && <Banner title="Could not load integrations.">{' '}{list.error}</Banner>}
      {adding && drivers.data && <CreateForm drivers={drivers.data} onCancel={() => setAdding(false)} onDone={() => { setAdding(false); list.reload() }} />}

      {list.data && list.data.length === 0 && !adding && (
        <Empty title="No integrations yet">
          <p>Connect your Git host, container registry, Kubernetes clusters and database servers.</p>
          <Button onClick={() => setAdding(true)}>Add the first one</Button></Empty>
      )}

      {grouped.filter((g) => g.items.length > 0).map((g) => (
        <section key={g.kind} aria-label={kindLabel[g.kind]} className="mb-5">
          <h2 className="mb-2">{kindLabel[g.kind]}</h2>
          <Card className={stacked.card}>
            <Table className={stacked.table}>
              <TableHeader className={stacked.header}>
                <TableRow className={stacked.row}><TableHead scope="col" className={stacked.head}>Name</TableHead><TableHead scope="col" className={stacked.head}>Product</TableHead><TableHead scope="col" className={stacked.head}>Changed</TableHead><TableHead scope="col" className={stacked.head}>Actions</TableHead></TableRow>
              </TableHeader>
              <TableBody className={stacked.body}>
                {g.items.map((i) => <Row key={i.id} item={i} onChanged={list.reload} />)}
              </TableBody>
            </Table>
          </Card>
        </section>
      ))}
    </>
  )
}
