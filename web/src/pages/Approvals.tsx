import { useCallback, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { Banner, ErrorBanner, facts, pageHead, pageSub } from '../components'
import { useAction, useLoad } from '../hooks'
import { fullTime, relativeTime } from '../lib/format'
import { namespaceOf } from '../lib/naming'
import { useMe } from '../session'
import type { ProjectInput, RequestRecord } from '../types'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Input } from '@/ui/input'
import { Label } from '@/ui/label'

export const waitingPath = '/requests?all=true&status=awaiting_approval&limit=200'

/** Told to the navigation bar so its count updates the moment a decision is made. */
export const approvalsChanged = 'plinth:approvals-changed'

function describeProject(p: ProjectInput): string {
  const bits = [p.quota ?? 'bronze']
  if (p.use_db) bits.push(`${p.db_type ?? 'database'} database`)
  if (p.host_url) bits.push(p.host_url)
  if (p.public) bits.push('public repository')
  return bits.join(' · ')
}

function ApprovalCard({ rec, onDecided }: { rec: RequestRecord; onDecided: (message: string) => void }) {
  const me = useMe()
  const [note, setNote] = useState('')
  const own = rec.requested_by === me.email

  const decideFn = useCallback(
    async (action: 'approve' | 'reject') => {
      await api(`/requests/${rec.id}/${action}`, { method: 'POST', body: { note } })
      onDecided(`${action === 'approve' ? 'Approved' : 'Rejected'} ${rec.application}.`)
    },
    [rec.id, rec.application, note, onDecided],
  )
  const decide = useAction(decideFn)
  const noteId = `note-${rec.id}`

  return (
    <article className="mb-4" aria-label={`Request from ${rec.requested_by} for ${rec.application}`}>
      <Card>
        <CardHeader>
          <CardTitle role="heading" aria-level={2}>
            <Link to={`/requests/${rec.id}`} className="text-foreground no-underline hover:underline">{rec.application}</Link>
          </CardTitle>
          <p className={facts}>
            <span>Requested by <b>{rec.requested_by}</b>{rec.developer_email && <> for <b>{rec.developer_email}</b></>}</span>
            <span>Service bundle <b>{rec.service_bundle}</b></span>
            <span title={fullTime(rec.created_at)}>{relativeTime(rec.created_at)}</span>
          </p>
        </CardHeader>
        <CardContent>
          <ul className="m-0 mb-4 grid list-none gap-2 p-0">
            {rec.payload.projects.map((p) => (
              <li key={p.name} className="border-l-2 pl-2.5">
                <strong>{p.name}</strong> <span className="font-mono text-[0.86em] text-muted-foreground">{namespaceOf(rec.application, p.name)}</span>
                <div className="text-sm text-muted-foreground">{describeProject(p)}</div>
              </li>
            ))}
          </ul>

          <ErrorBanner message={decide.error} details={decide.details} />
          <div className="mb-3.5 grid gap-1.5">
            <Label htmlFor={noteId}>Note <span className="font-normal text-muted-foreground">(required to reject)</span></Label>
            <Input id={noteId} type="text" value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} placeholder="Why, or what to change" autoComplete="off" />
            <p className="m-0 text-sm text-muted-foreground">The requester sees this, and it is kept in the audit log.</p>
          </div>
          {own && <Banner kind="info" title="You asked for this one.">{' '}Another administrator or platform engineer has to approve it. You can still reject it.</Banner>}
          <div className="flex flex-wrap gap-2">
            <Button disabled={decide.busy || own} onClick={() => void decide.run('approve')}>Approve</Button>
            <Button variant="destructive" disabled={decide.busy || note.trim().length < 3} onClick={() => void decide.run('reject')}>Reject</Button>
          </div>
        </CardContent>
      </Card>
    </article>
  )
}

export function ApprovalsPage() {
  const { data, error, loading, reload } = useLoad((s) => api<RequestRecord[]>(waitingPath, { signal: s }), [], () => 10000)
  const [message, setMessage] = useState('')
  const done = useCallback(
    (m: string) => {
      setMessage(m)
      reload()
      window.dispatchEvent(new Event(approvalsChanged))
    },
    [reload],
  )

  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Approvals</h1>
          <p className={pageSub}>Requests for service bundles that need approval. Nothing is set up until you approve.</p>
        </div>
      </div>
      {message && <Banner kind="info">{message}</Banner>}
      {error && <Banner title="Could not load the queue.">{' '}{error}</Banner>}
      {loading && !data && <p className="text-muted-foreground" role="status">Loading…</p>}
      {data && data.length === 0 && (
        <Card className="items-center text-center">
          <CardHeader className="w-full">
            <CardTitle role="heading" aria-level={2}>Nothing is waiting</CardTitle>
          </CardHeader>
          <CardContent className="text-muted-foreground">Requests that need approval show up here as soon as they are submitted.</CardContent>
        </Card>
      )}
      {data?.map((r) => <ApprovalCard key={r.id} rec={r} onDecided={done} />)}
    </>
  )
}
