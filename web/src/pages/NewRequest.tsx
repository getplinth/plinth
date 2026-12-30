import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { Banner, ErrorBanner, Field, describe } from '../components'
import { useAction, useLoad } from '../hooks'
import { useMe } from '../session'
import { databaseTitle } from '../lib/drivers'
import { emptyProject, hasErrors, toPayload, validate, type FormErrors, type NewRequestForm, type ProjectForm } from '../lib/form'
import { namespaceOf, normalize } from '../lib/naming'
import type { BlueprintSummary, QuotaTier, RequestRecord, Team } from '../types'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Checkbox } from '@/ui/checkbox'
import { Input } from '@/ui/input'
import { Label } from '@/ui/label'
import { NativeSelect, NativeSelectOption } from '@/ui/native-select'

const tierSummary = (t: QuotaTier) => `${t.pods} pods, ${t.requests.cpu} CPU, ${t.requests.memory} memory`

const pair = 'grid gap-x-3.5 sm:grid-cols-2'

/** A checkbox with a title and a line that explains it. */
function CheckRow({ id, checked, onChange, title, children }: { id: string; checked: boolean; onChange: (checked: boolean) => void; title: string; children: ReactNode }) {
  return (
    <div className="mb-3.5 flex items-start gap-2.5">
      <Checkbox id={id} checked={checked} onCheckedChange={(v) => onChange(v === true)} />
      <Label htmlFor={id} className="flex-col items-start gap-1 leading-snug">
        {title}
        <span className="font-normal text-muted-foreground">{children}</span>
      </Label>
    </div>
  )
}

export function NewRequestPage() {
  const navigate = useNavigate()
  const me = useMe()
  const blueprints = useLoad((signal) => api<BlueprintSummary[]>('/blueprints?view=summary', { signal }), [])
  const teams = useLoad((signal) => api<Team[]>('/tenants', { signal }), [])
  const tiers = useLoad((signal) => api<Record<string, QuotaTier>>('/quota-tiers', { signal }), [])

  const [form, setForm] = useState<NewRequestForm>({ blueprint: '', tenant: '', projects: [emptyProject()] })
  const [submitted, setSubmitted] = useState(false)
  const summaryRef = useRef<HTMLDivElement>(null)

  // Preselect when there is only one blueprint.
  useEffect(() => {
    if (blueprints.data?.length === 1 && !form.blueprint) setForm((f) => ({ ...f, blueprint: blueprints.data![0]!.name }))
  }, [blueprints.data, form.blueprint])

  const bp = blueprints.data?.find((b) => b.name === form.blueprint)
  const tierNames = useMemo(() => Object.keys(tiers.data ?? {}).sort((a, b) => (tiers.data![a]!.pods - tiers.data![b]!.pods)), [tiers.data])
  const errors = validate(form)
  const myTeam = teams.data?.find((t) => t.name === normalize(form.tenant))
  const shown: FormErrors = submitted ? errors : { projects: form.projects.map(() => ({})) }

  const send = useCallback(async () => {
    const rec = await api<RequestRecord>('/requests', { method: 'POST', body: toPayload(form) })
    navigate(`/requests/${rec.id}`)
  }, [form, navigate])
  const submit = useAction(send)

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    if (hasErrors(errors)) {
      summaryRef.current?.focus()
      return
    }
    await submit.run()
  }

  const setProject = (i: number, patch: Partial<ProjectForm>) =>
    setForm((f) => ({ ...f, projects: f.projects.map((p, j) => (j === i ? { ...p, ...patch } : p)) }))
  const defaultQuota = tierNames[0] ?? 'bronze'
  const defaultDb = bp?.database_types[0] ?? ''
  const problemCount = submitted ? errors.projects.reduce((n, p) => n + Object.keys(p).length, 0) + (errors.tenant ? 1 : 0) + (errors.blueprint ? 1 : 0) + (errors.developerEmail ? 1 : 0) : 0

  if (blueprints.loading && !blueprints.data) return <p className="muted" role="status">Loading…</p>
  if (blueprints.data && blueprints.data.length === 0) {
    return (
      <Card className="items-center text-center">
        <CardHeader className="w-full">
          <CardTitle role="heading" aria-level={2}>Nothing to request yet</CardTitle>
        </CardHeader>
        <CardContent className="text-muted-foreground">An administrator has to create a blueprint before projects can be requested.</CardContent>
      </Card>
    )
  }

  return (
    <>
      <div className="page-head">
        <div>
          <h1>New request</h1>
          <p className="sub">Tell Plinth what to set up. It creates the repository, registry project, namespace and database for each project.</p>
        </div>
      </div>

      <form onSubmit={onSubmit} noValidate>
        {blueprints.error && <Banner title="Could not load blueprints.">{' '}{blueprints.error}</Banner>}
        <div ref={summaryRef} tabIndex={-1}>
          {problemCount > 0 && <Banner title={`${problemCount} ${problemCount === 1 ? 'thing needs' : 'things need'} fixing below.`} />}
          <ErrorBanner message={submit.error} details={submit.details} />
        </div>

        <Card className="mb-4">
          <CardHeader>
            <CardTitle role="heading" aria-level={2}>Team</CardTitle>
          </CardHeader>
          <CardContent>
          <div className={pair}>
            <Field id="blueprint" label="Blueprint" error={shown.blueprint} hint={bp ? `Sets up ${bp.environments.join(', ')}${bp.has_registry ? ', with a container registry' : ''}.${bp.requires_approval ? ' An administrator has to approve it first.' : ''}` : 'The combination of systems your projects are created in.'}>
              <NativeSelect className="w-full" id="blueprint" value={form.blueprint} onChange={(e) => setForm({ ...form, blueprint: e.target.value, projects: form.projects.map((p) => ({ ...p, useDb: false, useTemplate: true })) })} {...describe('blueprint', shown.blueprint)}>
                <NativeSelectOption value="">Choose a blueprint…</NativeSelectOption>
                {blueprints.data?.map((b) => (
                  <NativeSelectOption key={b.name} value={b.name}>{b.name}</NativeSelectOption>
                ))}
              </NativeSelect>
            </Field>
            <Field id="tenant" label="Team name" error={shown.tenant} hint={myTeam ? `You are in this team (${myTeam.role}). The project is added to it.` : `Lowercase letters, numbers and dashes. A new name creates the team and makes ${form.developerEmail?.trim() ? 'the developer' : 'you'} its owner.`}>
              <Input id="tenant" type="text" list="my-teams" autoComplete="off" value={form.tenant} onChange={(e) => setForm({ ...form, tenant: e.target.value })} placeholder="payments" {...describe('tenant', shown.tenant, 'x')} />
              <datalist id="my-teams">{teams.data?.map((t) => <option key={t.name} value={t.name} />)}</datalist>
            </Field>
          </div>
          {me.role === 'engineer' && (
            <Field id="developer" label="Developer's email" optional error={shown.developerEmail} hint="Who this is for. They join the team, or are invited if they have no account yet. Leave empty to request for yourself.">
              <Input id="developer" type="text" inputMode="email" autoComplete="off" value={form.developerEmail ?? ''} onChange={(e) => setForm({ ...form, developerEmail: e.target.value })} {...describe('developer', shown.developerEmail, 'x')} />
            </Field>
          )}
          </CardContent>
        </Card>

        {form.projects.map((p, i) => {
          const e = shown.projects[i] ?? {}
          const id = `p${i}`
          const ns = p.name.trim() && form.tenant.trim() ? namespaceOf(form.tenant, p.name) : ''
          return (
            <fieldset key={i} className="m-0 mb-4 min-w-0 border-0 p-0">
              <legend className="sr-only">Project {i + 1}</legend>
              <Card>
              <CardHeader className="flex items-center justify-between">
                <CardTitle role="heading" aria-level={2}>Project {form.projects.length > 1 ? i + 1 : ''}</CardTitle>
                {form.projects.length > 1 && (
                  <Button type="button" variant="ghost" size="sm" onClick={() => setForm({ ...form, projects: form.projects.filter((_, j) => j !== i) })}>
                    Remove
                  </Button>
                )}
              </CardHeader>
              <CardContent>
              <div className={pair}>
                <Field id={`${id}-name`} label="Project name" error={e.name} hint="Used in the repository, registry project and namespace.">
                  <Input id={`${id}-name`} type="text" autoComplete="off" value={p.name} onChange={(ev) => setProject(i, { name: ev.target.value })} placeholder="checkout" {...describe(`${id}-name`, e.name, 'x')} />
                </Field>
                <Field id={`${id}-quota`} label="Size" hint={tiers.data?.[p.quota] ? tierSummary(tiers.data[p.quota]!) : undefined}>
                  <NativeSelect className="w-full" id={`${id}-quota`} value={p.quota} onChange={(ev) => setProject(i, { quota: ev.target.value })}>
                    {tierNames.length === 0 && <NativeSelectOption value={p.quota}>{p.quota}</NativeSelectOption>}
                    {tierNames.map((t) => (
                      <NativeSelectOption key={t} value={t}>{t}</NativeSelectOption>
                    ))}
                  </NativeSelect>
                </Field>
              </div>
              {ns && (
                <p className="mb-3 rounded-lg border border-dashed px-2.5 py-2 text-sm text-muted-foreground">
                  Creates <code>{normalize(form.tenant)}/{normalize(p.name)}</code> in Git, and the namespace and registry project <code>{ns}</code>
                  {bp ? <> in {bp.environments.join(' and ')}</> : null}.
                </p>
              )}
              <Field id={`${id}-desc`} label="Description" optional>
                <Input id={`${id}-desc`} type="text" value={p.description} onChange={(ev) => setProject(i, { description: ev.target.value })} />
              </Field>
              <div className={pair}>
                <Field id={`${id}-host`} label="Host name" optional error={e.host} hint="Where the app will be reachable. Saved as the HOST variable.">
                  <Input id={`${id}-host`} type="text" autoComplete="off" value={p.host} onChange={(ev) => setProject(i, { host: ev.target.value })} placeholder="checkout.example.com" {...describe(`${id}-host`, e.host, 'x')} />
                </Field>
                <Field id={`${id}-port`} label="Port" optional error={e.port} hint="The port the app listens on. Saved as PORT.">
                  <Input id={`${id}-port`} type="text" inputMode="numeric" autoComplete="off" value={p.port} onChange={(ev) => setProject(i, { port: ev.target.value })} placeholder="8080" {...describe(`${id}-port`, e.port, 'x')} />
                </Field>
              </div>
              {bp?.has_database ? (
                <>
                  <CheckRow id={`${id}-db`} checked={p.useDb} onChange={(on) => setProject(i, { useDb: on, dbType: on ? p.dbType || defaultDb : p.dbType })} title="Needs a database">
                    A separate database and login per environment. The password goes to the repository and the namespace, not to Plinth.
                  </CheckRow>
                  {p.useDb && (
                    <Field id={`${id}-dbtype`} label="Database type" error={e.dbType}>
                      <NativeSelect className="w-full" id={`${id}-dbtype`} value={p.dbType} onChange={(ev) => setProject(i, { dbType: ev.target.value })} {...describe(`${id}-dbtype`, e.dbType)}>
                        <NativeSelectOption value="">Choose…</NativeSelectOption>
                        {bp.database_types.map((t) => (
                          <NativeSelectOption key={t} value={t}>{databaseTitle(t)}</NativeSelectOption>
                        ))}
                      </NativeSelect>
                    </Field>
                  )}
                </>
              ) : (
                form.blueprint && <p className="mb-3.5 text-sm text-muted-foreground">This blueprint has no database servers.</p>
              )}
              {bp?.has_template && (
                <CheckRow id={`${id}-template`} checked={p.useTemplate} onChange={(on) => setProject(i, { useTemplate: on })} title="Start from the template">
                  Untick for a completely empty repository, without the blueprint's starter files or extra branches.
                </CheckRow>
              )}
              <CheckRow id={`${id}-public`} checked={p.isPublic} onChange={(on) => setProject(i, { isPublic: on })} title="Public repository">
                Anyone who can reach the Git host can read it. Private by default.
              </CheckRow>
              </CardContent>
              </Card>
            </fieldset>
          )
        })}

        <div className="mb-6">
          <Button type="button" variant="outline" onClick={() => setForm({ ...form, projects: [...form.projects, emptyProject(defaultQuota, defaultDb)] })}>
            Add another project
          </Button>
        </div>

        <div className="flex gap-2">
          <Button type="submit" disabled={submit.busy}>{submit.busy ? 'Submitting…' : bp?.requires_approval ? 'Submit for approval' : 'Submit request'}</Button>
          <Button asChild variant="ghost">
            <Link className="no-underline" to="/">Cancel</Link>
          </Button>
        </div>
      </form>
    </>
  )
}
