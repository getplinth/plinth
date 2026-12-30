import { useCallback, useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api } from '../api'
import { Banner, ConfirmButton, Courses, ErrorBanner, Field, StatusPill, facts, pageHead } from '../components'
import { useAction, useLoad } from '../hooks'
import { fullTime, relativeTime } from '../lib/format'
import { progress } from '../lib/steps'
import { useMe } from '../session'
import type { RequestRecord, Team } from '../types'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Input } from '@/ui/input'

const active = (r?: RequestRecord) => r?.status === 'awaiting_approval' || r?.status === 'pending' || r?.status === 'running'

/** Outputs are plain facts about what was created; show those that help. */
function outputRows(rec: RequestRecord): [string, string][] {
  const rows: [string, string][] = []
  for (const [k, v] of Object.entries(rec.state.outputs)) {
    if (/\.(created|populated|issued|default_branch|name)$/.test(k)) continue
    rows.push([k, v])
  }
  return rows.sort((a, b) => a[0].localeCompare(b[0]))
}

/** Steps that ran (or tried to) and so may have left something behind. */
function leftBehind(rec: RequestRecord): string[] {
  return Object.entries(rec.state.steps)
    .filter(([, s]) => s.status === 'succeeded' || s.status === 'failed' || s.status === 'running')
    .map(([k]) => k)
    .sort()
}

function ReleaseForm({ rec, onDone, onCancel }: { rec: RequestRecord; onDone: () => void; onCancel: () => void }) {
  const [note, setNote] = useState('')
  const sendFn = useCallback(async () => {
    await api(`/requests/${rec.id}/release`, { method: 'POST', body: { note: note.trim() } })
    onDone()
  }, [rec.id, note, onDone])
  const send = useAction(sendFn)
  const ran = leftBehind(rec)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (note.trim().length >= 3) await send.run()
  }
  return (
    <form className="mb-4" onSubmit={submit} noValidate>
    <Card>
      <CardHeader>
        <CardTitle role="heading" aria-level={2}>Give up this request</CardTitle>
      </CardHeader>
      <CardContent>
          <p>
            The team and project names it reserved become free for anyone to use. <b>Nothing that was already created is removed.</b> Clean
            it up first, or whoever uses the names next will pick it up.
          </p>
          {ran.length > 0 && (
            <>
              <p className="m-0 text-[0.85rem] text-muted-foreground">These steps ran or were tried, so something may exist:</p>
              <ul className="font-mono text-[0.86em] m-0 mb-4 grid list-none gap-2 p-0">{ran.map((s) => <li key={s} className="border-l-2 pl-2.5">{s}</li>)}</ul>
            </>
          )}
          <ErrorBanner message={send.error} details={send.details} />
          <Field id="release-note" label="Why is it given up?" hint="Kept in the audit log. For example what you cleaned up.">
            <Input id="release-note" type="text" autoComplete="off" value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
          <div className="flex flex-wrap gap-2">
            <Button type="submit" variant="destructive" disabled={send.busy || note.trim().length < 3}>{send.busy ? 'Releasing…' : 'Release the names'}</Button>
            <Button type="button" variant="outline" onClick={onCancel}>Cancel</Button>
          </div>
      </CardContent>
    </Card>
    </form>
  )
}

export function RequestPage() {
  const { id = '' } = useParams()
  const { data: rec, error, loading, reload } = useLoad(
    (signal) => api<RequestRecord>(`/requests/${id}`, { signal }),
    [id],
    (r) => (active(r) ? 1500 : 0),
  )
  const retryFn = useCallback(async () => {
    await api(`/requests/${id}/retry`, { method: 'POST' })
    reload()
  }, [id, reload])
  const retry = useAction(retryFn)
  const withdrawFn = useCallback(async () => {
    await api(`/requests/${id}/cancel`, { method: 'POST' })
    reload()
  }, [id, reload])
  const withdraw = useAction(withdrawFn)
  const me = useMe()
  const [releasing, setReleasing] = useState(false)
  // Teammates may retry; owners may also withdraw. A missing team (not a member) just means no extra rights.
  const team = useLoad(async (s) => (rec ? api<Team>(`/tenants/${rec.tenant}`, { signal: s }).catch(() => null) : null), [rec?.tenant])
  const teamRole = team.data?.role ?? ''

  if (loading && !rec) return <p className="text-muted-foreground" role="status">Loading request…</p>
  if (error && !rec) {
    return (
      <>
        <Link className="mb-2.5 inline-block text-[0.9rem] text-muted-foreground" to="/">← Requests</Link>
        <Banner title="This request could not be opened.">{' '}{error}</Banner>
      </>
    )
  }
  if (!rec) return null

  const p = progress(rec)
  const outputs = outputRows(rec)
  const failedStep = Object.entries(rec.state.steps).find(([, s]) => s.status === 'failed')

  return (
    <>
      <Link className="mb-2.5 inline-block text-[0.9rem] text-muted-foreground" to="/">← Requests</Link>
      <div className={pageHead}>
        <div>
          <h1>{rec.tenant}</h1>
          <p className={facts}>
            <span>Service bundle <b>{rec.blueprint}</b></span>
            <span>Requested by <b>{rec.requested_by}</b>{rec.developer_email && <> for <b>{rec.developer_email}</b></>}</span>
            <span title={fullTime(rec.created_at)}>{relativeTime(rec.created_at)}</span>
            {rec.decided_by && rec.status !== 'rejected' && rec.status !== 'cancelled' && rec.status !== 'abandoned' && <span>Approved by <b>{rec.decided_by}</b></span>}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <StatusPill status={rec.status} />
          {p.total > 0 && <span className="text-muted-foreground">{p.done} of {p.total} steps done</span>}
          {rec.status === 'awaiting_approval' && (me.role === 'admin' || teamRole === 'owner' || rec.requested_by === me.email) && (
            <ConfirmButton label="Withdraw request" confirmLabel="Confirm withdraw" disabled={withdraw.busy} onConfirm={() => void withdraw.run()} />
          )}
          {rec.status === 'failed' && (me.role === 'admin' || me.role === 'engineer' || teamRole !== '') && (
            <Button disabled={retry.busy} onClick={() => void retry.run()}>
              {retry.busy ? 'Retrying…' : 'Retry failed steps'}
            </Button>
          )}
          {rec.status === 'failed' && (me.role === 'admin' || me.role === 'engineer') && !releasing && (
            <Button variant="outline" onClick={() => setReleasing(true)}>Give up…</Button>
          )}
        </div>
      </div>

      {releasing && rec.status === 'failed' && (
        <ReleaseForm rec={rec} onCancel={() => setReleasing(false)} onDone={() => { setReleasing(false); reload() }} />
      )}
      <ErrorBanner message={retry.error} details={retry.details} />
      <ErrorBanner message={withdraw.error} details={withdraw.details} />
      {rec.status === 'awaiting_approval' && (
        <Banner kind="warn" title="Waiting for approval.">
          {' '}
          This service bundle needs an administrator or platform engineer to approve the request before anything is set up. Nothing has been created yet.
          {(me.role === 'admin' || me.role === 'engineer') && rec.requested_by !== me.email && (
            <> <Link to="/admin/approvals">Review it in Approvals.</Link></>
          )}
          {(me.role === 'admin' || me.role === 'engineer') && rec.requested_by === me.email && <> Because you asked for it, another administrator or platform engineer has to approve it.</>}
        </Banner>
      )}
      {rec.status === 'rejected' && (
        <Banner title={`Rejected by ${rec.decided_by ?? 'an approver'}.`}>
          {' '}
          {rec.decision_note ? <>Their reason: “{rec.decision_note}” </> : null}
          Nothing was set up. Change the request and submit it again.
        </Banner>
      )}
      {rec.status === 'abandoned' && (
        <Banner kind="info" title={`Given up by ${rec.decided_by ?? 'an approver'}.`}>
          {' '}
          {rec.decision_note ? <>Reason: “{rec.decision_note}” </> : null}
          The names are free again. What the steps below had already created was not removed.
        </Banner>
      )}
      {rec.status === 'cancelled' && (
        <Banner kind="info" title="Withdrawn.">
          {' '}
          {rec.decision_note ? <>{rec.decision_note} </> : null}
          Nothing was set up.
        </Banner>
      )}
      {rec.status === 'failed' && (
        <Banner title="This request stopped.">
          {' '}
          {failedStep ? (
            <>
              A step did not finish: {failedStep[1].error || 'no reason was reported'}. Steps that already finished are kept, and a retry starts at the one that
              failed.
            </>
          ) : (
            rec.error
          )}
        </Banner>
      )}
      {rec.status === 'succeeded' && (
        <Banner kind="info" title="Everything is set up.">
          {' '}
          Repositories, registry access, namespaces and databases are ready. Credentials were delivered to the repository variables and the namespaces; Plinth does not keep them.
        </Banner>
      )}

      <Courses rec={rec} />

      {outputs.length > 0 && (
        <Card className="mt-4">
          <CardContent>
          <details>
            <summary className="cursor-pointer font-semibold">What was created ({outputs.length})</summary>
            <dl className="mt-2 mb-0 grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1 [&_dd]:m-0 [&_dd]:wrap-anywhere [&_dt]:font-mono [&_dt]:text-[0.82rem] [&_dt]:text-muted-foreground">
              {outputs.map(([k, v]) => (
                <div key={k} style={{ display: 'contents' }}>
                  <dt>{k}</dt>
                  <dd>{/^https?:\/\//.test(v) ? <a href={v} target="_blank" rel="noreferrer noopener">{v}</a> : v}</dd>
                </div>
              ))}
            </dl>
          </details>
          </CardContent>
        </Card>
      )}
    </>
  )
}
