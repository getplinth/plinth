import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { Banner, CheckRow, ErrorBanner, Field, describe, pageHead, pageSub } from '../components'
import { useAction, useLoad } from '../hooks'
import { useMe } from '../session'
import { databaseTitle, driverTitle } from '../lib/drivers'
import { gitGroupWord } from '../lib/git-words'
import { emptyProject, hasErrors, toPayload, validate, type FormErrors, type NewRequestForm, type ProjectForm } from '../lib/form'
import { BundleInfo } from '../bundle-info'
import { namespaceOf, normalize } from '../lib/naming'
import { ProjectNameStatus } from '../name-status'
import type { BlueprintSummary, QuotaTier, RequestRecord, Team } from '../types'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Input } from '@/ui/input'
import { NativeSelect, NativeSelectOption } from '@/ui/native-select'

const tierSummary = (t: QuotaTier) => `${t.pods} pods, ${t.requests.cpu} CPU, ${t.requests.memory} memory`

const pair = 'grid gap-x-3.5 sm:grid-cols-2'

export function NewRequestPage() {
  const navigate = useNavigate()
  const me = useMe()
  const blueprints = useLoad((signal) => api<BlueprintSummary[]>('/service-bundles?view=summary', { signal }), [])
  const teams = useLoad((signal) => api<Team[]>('/applications', { signal }), [])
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
  // The words of the chosen bundle's Git host.
  const word = gitGroupWord(bp?.git_driver)
  const Word = word[0]!.toUpperCase() + word.slice(1)
  const errors = validate(form, word)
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

  // What to ask about project i, once everything the answer depends on is filled in.
  const nameCheck = (i: number): string => {
    const e = errors.projects[i]
    if (errors.blueprint || errors.tenant || !e || e.name || e.dbType) return ''
    const { name, quota, useDb, dbType } = form.projects[i]!
    return JSON.stringify(toPayload({ blueprint: form.blueprint, tenant: form.tenant, projects: [{ ...emptyProject(quota), name, useDb, dbType }] }))
  }

  const setProject = (i: number, patch: Partial<ProjectForm>) =>
    setForm((f) => ({ ...f, projects: f.projects.map((p, j) => (j === i ? { ...p, ...patch } : p)) }))
  const defaultQuota = tierNames[0] ?? 'bronze'
  const defaultDb = bp?.database_types[0] ?? ''
  const problemCount = submitted ? errors.projects.reduce((n, p) => n + Object.keys(p).length, 0) + (errors.tenant ? 1 : 0) + (errors.blueprint ? 1 : 0) + (errors.developerEmail ? 1 : 0) : 0

  if (blueprints.loading && !blueprints.data) return <p className="text-muted-foreground" role="status">Loading…</p>
  if (blueprints.data && blueprints.data.length === 0) {
    return (
      <Card className="items-center text-center">
        <CardHeader className="w-full">
          <CardTitle role="heading" aria-level={2}>Nothing to request yet</CardTitle>
        </CardHeader>
        <CardContent className="text-muted-foreground">An administrator has to create a service bundle before projects can be requested.</CardContent>
      </Card>
    )
  }

  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>New request</h1>
          <p className={pageSub}>Tell Plinth what to set up. It creates the repository, registry project, namespace and database for each project.</p>
        </div>
      </div>

      <form onSubmit={onSubmit} noValidate>
        {blueprints.error && <Banner title="Could not load service bundles.">{' '}{blueprints.error}</Banner>}
        <div ref={summaryRef} tabIndex={-1}>
          {problemCount > 0 && <Banner title={`${problemCount} ${problemCount === 1 ? 'thing needs' : 'things need'} fixing below.`} />}
          <ErrorBanner message={submit.error} details={submit.details} />
        </div>

        {/* Not clipped, so that the service bundle's details can hang below the card. */}
        <Card className="mb-4 overflow-visible">
          <CardHeader>
            <CardTitle role="heading" aria-level={2}>{Word}</CardTitle>
          </CardHeader>
          <CardContent>
          <div className={pair}>
            <Field id="blueprint" label="Service bundle" error={shown.blueprint} hint={bp ? `Sets up ${bp.environments.join(', ')}${bp.has_registry ? ', with a container registry' : ''}.${bp.requires_approval ? ' An administrator or platform engineer has to approve it first.' : ''}` : 'The set of services your projects get.'}>
              <div className="flex items-center gap-1.5">
                <NativeSelect className="w-full" id="blueprint" value={form.blueprint} onChange={(e) => setForm({ ...form, blueprint: e.target.value, projects: form.projects.map((p) => ({ ...p, useDb: false, useTemplate: true })) })} {...describe('blueprint', shown.blueprint)}>
                  <NativeSelectOption value="">Choose a service bundle…</NativeSelectOption>
                  {blueprints.data?.map((b) => (
                    <NativeSelectOption key={b.name} value={b.name}>{b.name}</NativeSelectOption>
                  ))}
                </NativeSelect>
                {bp && <BundleInfo key={bp.name} bundle={bp} />}
              </div>
              {bp?.description && <p className="m-0 text-sm break-words">{bp.description}</p>}
            </Field>
            <Field id="tenant" label={`${Word} name`} error={shown.tenant} hint={myTeam ? `You have requested for this ${word} before. The project is added to it.` : `Lowercase letters, numbers and dashes. A new name creates the ${word}.`}>
              <Input id="tenant" type="text" list="my-teams" autoComplete="off" value={form.tenant} onChange={(e) => setForm({ ...form, tenant: e.target.value })} placeholder="payments" {...describe('tenant', shown.tenant, 'x')} />
              <datalist id="my-teams">{teams.data?.map((t) => <option key={t.name} value={t.name} />)}</datalist>
            </Field>
          </div>
          {me.role === 'engineer' && (
            <Field id="developer" label="Developer's email" optional error={shown.developerEmail} hint="Who this is for. They see the request when they sign in with this address. Leave empty to request for yourself.">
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
                <div>
                  <Field id={`${id}-name`} label="Project name" error={e.name} hint={`A repository in that ${word}, and part of the registry and namespace names.`}>
                    <Input id={`${id}-name`} type="text" autoComplete="off" value={p.name} onChange={(ev) => setProject(i, { name: ev.target.value })} placeholder="checkout" {...describe(`${id}-name`, e.name, 'x')} />
                  </Field>
                  <ProjectNameStatus body={nameCheck(i)} />
                </div>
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
                  Creates {word} <code>{normalize(form.tenant)}</code>, project <code>{normalize(p.name)}</code> in {bp ? driverTitle(bp.git_driver) : 'Git'}, and the namespace and registry project <code>{ns}</code>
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
                form.blueprint && <p className="mb-3.5 text-sm text-muted-foreground">This service bundle has no database servers.</p>
              )}
              {bp?.has_template && (
                <CheckRow id={`${id}-template`} checked={p.useTemplate} onChange={(on) => setProject(i, { useTemplate: on })} title="Start from the template">
                  Untick for a completely empty repository, without the service bundle's starter files or extra branches.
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
