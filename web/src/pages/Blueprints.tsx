import { useCallback, useState, type FormEvent } from 'react'
import { api } from '../api'
import { Banner, CheckRow, ConfirmButton, Empty, ErrorBanner, Field, pageHead, pageSub } from '../components'
import { useAction, useLoad } from '../hooks'
import type { Blueprint, BlueprintEnv, Integration } from '../types'
import { Badge } from '@/ui/badge'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Input } from '@/ui/input'
import { NativeSelect, NativeSelectOption } from '@/ui/native-select'

interface VarRow {
  key: string
  value: string
}

const blankEnv = (): BlueprintEnv => ({ name: '', cluster: '', database: '', access_prefix: '', ingress_namespace: '' })

function toForm(b?: Blueprint) {
  return {
    name: b?.name ?? '',
    description: b?.description ?? '',
    git_source: b?.git_source ?? '',
    registry: b?.registry ?? '',
    git_parent: b?.git_parent ?? '',
    template_repo: b?.template_repo ?? '',
    branches: (b?.extra_branches ?? []).join(', '),
    approval: b?.requires_approval ?? false,
    vars: Object.entries(b?.template_vars ?? {}).map(([key, value]): VarRow => ({ key, value })),
    envs: b?.environments.length ? b.environments.map((e) => ({ ...blankEnv(), ...e })) : [blankEnv()],
  }
}

function Editor({ existing, integrations, onDone, onCancel }: { existing?: Blueprint; integrations: Integration[]; onDone: () => void; onCancel: () => void }) {
  const [f, setF] = useState(() => toForm(existing))
  const [tried, setTried] = useState(false)
  const of = (kind: string) => integrations.filter((i) => i.kind === kind)

  const body = () => ({
    name: f.name.trim(),
    description: f.description.trim() || undefined,
    git_source: f.git_source,
    registry: f.registry || undefined,
    git_parent: f.git_parent.trim() || undefined,
    template_repo: f.template_repo.trim() || undefined,
    template_vars: Object.fromEntries(f.vars.filter((v) => v.key.trim()).map((v) => [v.key.trim(), v.value])),
    extra_branches: f.branches.split(',').map((s) => s.trim()).filter(Boolean),
    requires_approval: f.approval,
    environments: f.envs.map((e) => ({
      name: e.name.trim(),
      cluster: e.cluster,
      database: e.database || undefined,
      access_prefix: e.access_prefix?.trim() || undefined,
      ingress_namespace: e.ingress_namespace?.trim() || undefined,
    })),
  })
  const send = useCallback(async () => {
    if (existing) await api(`/service-bundles/${existing.name}`, { method: 'PUT', body: body() })
    else await api('/service-bundles', { method: 'POST', body: body() })
    onDone()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [f, existing, onDone])
  const save = useAction(send)

  // Environments are kept apart: each has its own cluster and, if it has one, database server.
  const sharing = (field: 'cluster' | 'database', what: string) => {
    const second = f.envs.find((e, i) => e[field] && f.envs.findIndex((o) => o[field] === e[field]) !== i)
    if (!second) return undefined
    const first = f.envs.find((e) => e[field] === second[field])!
    return `Environments “${first.name}” and “${second.name}” both use ${what} “${second[field]}”: each needs its own ${what}.`
  }
  const shared = sharing('cluster', 'cluster') ?? sharing('database', 'database server')

  const problems = {
    name: !f.name.trim() ? 'Enter a name.' : !/^[a-z0-9][a-z0-9-]*$/.test(f.name.trim()) ? 'Use lowercase letters, numbers and dashes.' : undefined,
    git: !f.git_source ? 'Choose the Git host.' : undefined,
    envs: f.envs.some((e) => !e.name.trim() || !e.cluster) ? 'Every environment needs a name and a cluster.' : undefined,
  }
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (problems.name || problems.git || problems.envs || shared) return
    await save.run()
  }
  const setEnv = (i: number, patch: Partial<BlueprintEnv>) => setF({ ...f, envs: f.envs.map((e, j) => (j === i ? { ...e, ...patch } : e)) })
  const move = (i: number, d: -1 | 1) => {
    const envs = [...f.envs]
    const j = i + d
    if (j < 0 || j >= envs.length) return
    ;[envs[i], envs[j]] = [envs[j]!, envs[i]!]
    setF({ ...f, envs })
  }
  const select = (id: string, kind: string, value: string, set: (v: string) => void, optional = false) => (
    <NativeSelect className="w-full" id={id} value={value} onChange={(e) => set(e.target.value)}>
      <NativeSelectOption value="">{optional ? 'None' : 'Choose…'}</NativeSelectOption>
      {of(kind).map((i) => <NativeSelectOption key={i.id} value={i.name}>{i.name}</NativeSelectOption>)}
    </NativeSelect>
  )

  return (
    <form className="mb-4" onSubmit={submit} noValidate>
    <Card>
    <CardHeader>
      <CardTitle role="heading" aria-level={2}>{existing ? `Edit ${existing.name}` : 'New service bundle'}</CardTitle>
    </CardHeader>
    <CardContent>
      <ErrorBanner message={save.error} details={save.details} />
      <div className="grid gap-x-3.5 sm:grid-cols-[repeat(auto-fit,minmax(210px,1fr))]">
        <Field id="bp-name" label="Name" error={tried ? problems.name : undefined} hint={existing ? 'A service bundle cannot be renamed.' : 'What developers choose in the request form.'}>
          <Input id="bp-name" type="text" autoComplete="off" value={f.name} disabled={!!existing} onChange={(e) => setF({ ...f, name: e.target.value })} placeholder="standard" />
        </Field>
        <Field id="bp-git" label="Git host" error={tried ? problems.git : undefined}>{select('bp-git', 'gitsource', f.git_source, (v) => setF({ ...f, git_source: v }))}</Field>
        <Field id="bp-reg" label="Container registry" optional>{select('bp-reg', 'registry', f.registry, (v) => setF({ ...f, registry: v }), true)}</Field>
      </div>
      <Field id="bp-description" label="Description" optional hint="One line that helps people choose. Shown on the request form.">
        <Input id="bp-description" type="text" maxLength={200} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} placeholder="Web applications with a PostgreSQL database" />
      </Field>
      <div className="grid gap-x-3.5 sm:grid-cols-[repeat(auto-fit,minmax(210px,1fr))]">
        <Field id="bp-parent" label="Git organization or group" optional hint="Where application groups are created. Some Git hosts ignore this.">
          <Input id="bp-parent" type="text" value={f.git_parent} onChange={(e) => setF({ ...f, git_parent: e.target.value })} placeholder="tenants" />
        </Field>
        <Field id="bp-tpl" label="Template repository" optional hint="Copied into every new repository, as owner/name.">
          <Input id="bp-tpl" type="text" value={f.template_repo} onChange={(e) => setF({ ...f, template_repo: e.target.value })} placeholder="platform/app-template" />
        </Field>
        <Field id="bp-branches" label="Extra branches" optional hint="Created from the default branch, separated by commas.">
          <Input id="bp-branches" type="text" value={f.branches} onChange={(e) => setF({ ...f, branches: e.target.value })} placeholder="develop, staging" />
        </Field>
      </div>

      <CheckRow id="bp-approval" checked={f.approval} onChange={(on) => setF({ ...f, approval: on })} title="Needs approval">
        Requests wait until an administrator or platform engineer other than the requester approves them. Nothing is set up before then.
      </CheckRow>

      <div className="mb-3.5 grid gap-1.5">
        <span className="text-sm font-medium">Replacements in the template <span className="font-normal text-muted-foreground">(optional)</span></span>
        <p className="text-sm text-muted-foreground">Text replaced in every template file. Use {'{project}'} and {'{application}'} in the value.</p>
        <div className="grid gap-2">
          {f.vars.map((v, i) => (
            <div className="grid gap-2 min-[860px]:grid-cols-[1fr_1fr_auto]" key={i}>
              <Input type="text" aria-label="Text to replace" placeholder="PROJECT_NAME" value={v.key} onChange={(e) => setF({ ...f, vars: f.vars.map((x, j) => (j === i ? { ...x, key: e.target.value } : x)) })} />
              <Input type="text" aria-label="Replacement" placeholder="{project}" value={v.value} onChange={(e) => setF({ ...f, vars: f.vars.map((x, j) => (j === i ? { ...x, value: e.target.value } : x)) })} />
              <Button type="button" variant="ghost" size="sm" onClick={() => setF({ ...f, vars: f.vars.filter((_, j) => j !== i) })}>Remove</Button>
            </div>
          ))}
        </div>
        <div><Button type="button" variant="outline" size="sm" onClick={() => setF({ ...f, vars: [...f.vars, { key: '', value: '' }] })}>Add a replacement</Button></div>
      </div>

      <div className="mb-3.5 grid gap-1.5">
        <span className="text-sm font-medium">Environments</span>
        <p className="text-sm text-muted-foreground">Created in this order. Each has its own cluster and, if it needs databases, its own database server.</p>
        {tried && problems.envs && <p className="text-sm font-medium text-destructive">{problems.envs}</p>}
        {shared && <p className="text-sm font-medium text-destructive" role="alert">{shared}</p>}
        {f.envs.map((e, i) => (
          <div className="grid grid-cols-2 items-end gap-2 [&>div]:mb-0 min-[860px]:grid-cols-[0.8fr_1fr_1fr_0.8fr_0.8fr_auto]" key={i}>
            <Field id={`env-${i}-name`} label="Name"><Input id={`env-${i}-name`} type="text" value={e.name} onChange={(ev) => setEnv(i, { name: ev.target.value })} placeholder="dev" /></Field>
            <Field id={`env-${i}-cluster`} label="Cluster">{select(`env-${i}-cluster`, 'cluster', e.cluster, (v) => setEnv(i, { cluster: v }))}</Field>
            <Field id={`env-${i}-db`} label="Database server" optional>{select(`env-${i}-db`, 'database', e.database ?? '', (v) => setEnv(i, { database: v }), true)}</Field>
            <Field id={`env-${i}-prefix`} label="Group prefix" optional><Input id={`env-${i}-prefix`} type="text" value={e.access_prefix ?? ''} onChange={(ev) => setEnv(i, { access_prefix: ev.target.value })} placeholder="oidc:" /></Field>
            <Field id={`env-${i}-ingress`} label="Ingress namespace" optional><Input id={`env-${i}-ingress`} type="text" value={e.ingress_namespace ?? ''} onChange={(ev) => setEnv(i, { ingress_namespace: ev.target.value })} placeholder="ingress" /></Field>
            <div className="flex flex-wrap gap-1">
              <Button type="button" variant="ghost" size="sm" aria-label={`Move ${e.name || 'environment'} up`} disabled={i === 0} onClick={() => move(i, -1)}>Up</Button>
              <Button type="button" variant="ghost" size="sm" aria-label={`Move ${e.name || 'environment'} down`} disabled={i === f.envs.length - 1} onClick={() => move(i, 1)}>Down</Button>
              <Button type="button" variant="ghost" size="sm" disabled={f.envs.length === 1} onClick={() => setF({ ...f, envs: f.envs.filter((_, j) => j !== i) })}>Remove</Button>
            </div>
          </div>
        ))}
        <div><Button type="button" variant="outline" size="sm" onClick={() => setF({ ...f, envs: [...f.envs, blankEnv()] })}>Add an environment</Button></div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Button disabled={save.busy}>{save.busy ? 'Saving…' : existing ? 'Save changes' : 'Create service bundle'}</Button>
        <Button type="button" variant="ghost" onClick={onCancel}>Cancel</Button>
      </div>
      </CardContent>
      </Card>
    </form>
  )
}

function BlueprintCard({ bp, integrations, onChanged }: { bp: Blueprint; integrations: Integration[]; onChanged: () => void }) {
  const [editing, setEditing] = useState(false)
  const delFn = useCallback(async () => {
    await api(`/service-bundles/${bp.name}`, { method: 'DELETE' })
    onChanged()
  }, [bp.name, onChanged])
  const del = useAction(delFn)

  if (editing) return <Editor existing={bp} integrations={integrations} onCancel={() => setEditing(false)} onDone={() => { setEditing(false); onChanged() }} />
  return (
    <Card className="mb-4">
      <CardHeader className="flex flex-wrap items-center justify-between gap-2">
        <CardTitle role="heading" aria-level={2}>{bp.name} {bp.requires_approval && <Badge variant="outline" className="ml-1.5 border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-400">needs approval</Badge>}</CardTitle>
        <div className="flex gap-2">
          <Button variant="outline" size="sm" onClick={() => setEditing(true)}>Edit</Button>
          <ConfirmButton label="Delete" confirmLabel="Confirm delete" disabled={del.busy} onConfirm={() => void del.run()} />
        </div>
      </CardHeader>
      <CardContent>
        {del.error && <p className="text-sm font-medium text-destructive">{del.error === 'still referenced by other objects' ? 'Requests were made with this service bundle, so it cannot be deleted.' : del.error}</p>}
        {bp.description && <p className="mt-0 mb-2 break-words">{bp.description}</p>}
        <dl className="m-0 grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1 [&_dd]:m-0 [&_dd]:break-words [&_dt]:font-mono [&_dt]:text-xs [&_dt]:text-muted-foreground">
          <dt>git host</dt><dd>{bp.git_source}{bp.git_parent ? ` (${bp.git_parent})` : ''}</dd>
          <dt>registry</dt><dd>{bp.registry || 'none'}</dd>
          <dt>template</dt><dd>{bp.template_repo || 'none'}{bp.extra_branches?.length ? `, plus branches ${bp.extra_branches.join(', ')}` : ''}</dd>
          <dt>environments</dt>
          <dd className="flex flex-wrap gap-1.5">{bp.environments.map((e) => (
            <Badge key={e.name} variant="outline" className="font-mono">{e.name}: {e.cluster}{e.database ? ` + ${e.database}` : ''}</Badge>
          ))}</dd>
        </dl>
      </CardContent>
    </Card>
  )
}

export function BlueprintsPage() {
  const bps = useLoad((s) => api<Blueprint[]>('/service-bundles', { signal: s }), [])
  const ints = useLoad((s) => api<Integration[]>('/integrations', { signal: s }), [])
  const [adding, setAdding] = useState(false)
  const noGit = ints.data && !ints.data.some((i) => i.kind === 'gitsource')
  const noCluster = ints.data && !ints.data.some((i) => i.kind === 'cluster')

  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Service bundles</h1>
          <p className={pageSub}>A service bundle is the set of services a project is created with. Developers pick one by name.</p>
        </div>
        {!adding && <Button onClick={() => setAdding(true)} disabled={!!(noGit || noCluster)}>New service bundle</Button>}
      </div>
      {bps.error && <Banner title="Could not load service bundles.">{' '}{bps.error}</Banner>}
      {(noGit || noCluster) && <Banner kind="warn" title="Add integrations first.">{' '}A service bundle needs at least a Git host and a Kubernetes cluster.</Banner>}
      {adding && ints.data && <Editor integrations={ints.data} onCancel={() => setAdding(false)} onDone={() => { setAdding(false); bps.reload() }} />}
      {bps.data?.length === 0 && !adding && !noGit && !noCluster && (
        <Empty title="No service bundles yet"><p>Combine your integrations into something developers can request.</p></Empty>
      )}
      {ints.data && bps.data?.map((b) => <BlueprintCard key={b.name} bp={b} integrations={ints.data!} onChanged={bps.reload} />)}
    </>
  )
}
