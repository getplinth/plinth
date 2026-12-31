import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api } from '../api'
import { Banner, StackGlyph, StatusPill, pageHead, pageSub } from '../components'
import { useLoad } from '../hooks'
import { fullTime, listProjects, relativeTime } from '../lib/format'
import { progress } from '../lib/steps'
import { useMe } from '../session'
import type { RequestRecord } from '../types'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Checkbox } from '@/ui/checkbox'
import { Label } from '@/ui/label'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { sub, stacked, titleLink } from '../table-styles'

const active = (list?: RequestRecord[]) => !!list?.some((r) => r.status === 'awaiting_approval' || r.status === 'pending' || r.status === 'running')

export function RequestsPage() {
  const me = useMe()
  const [everyone, setEveryone] = useState(false)
  const [params, setParams] = useSearchParams()
  const team = params.get('application') ?? ''
  const { data: all, error, loading } = useLoad(
    (signal) => api<RequestRecord[]>(`/requests${everyone ? '?all=true' : ''}`, { signal }),
    [everyone],
    (list) => (active(list) ? 3000 : 0),
  )

  const data = team ? all?.filter((r) => r.application === team) : all

  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Requests</h1>
          <p className={pageSub}>
            {team ? <>Requests of the application <b>{team}</b>. <Button variant="ghost" size="sm" onClick={() => setParams({})}>Show all</Button></> : everyone ? 'Every request on this platform.' : 'Your requests and those of your applications.'}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {(me.role === 'admin' || me.role === 'engineer') && (
            <div className="flex items-center gap-2">
              <Checkbox id="everyone" checked={everyone} onCheckedChange={(v) => setEveryone(v === true)} />
              <Label htmlFor="everyone">Show everyone's</Label>
            </div>
          )}
          <Button asChild>
            <Link className="no-underline" to="/new">New request</Link>
          </Button>
        </div>
      </div>

      {error && <Banner title="Could not load requests.">{' '}{error}</Banner>}
      {loading && !data && <p className="text-muted-foreground" role="status">Loading requests…</p>}

      {data && data.length === 0 && (
        <Card className="items-center text-center">
          <CardHeader className="w-full">
            <CardTitle role="heading" aria-level={2}>No requests yet</CardTitle>
          </CardHeader>
          <CardContent className="grid justify-items-center gap-3 text-muted-foreground">
            Ask for a repository, registry project, namespace and database in one go.
            <Button asChild>
              <Link className="no-underline" to="/new">Start a request</Link>
            </Button>
          </CardContent>
        </Card>
      )}

      {data && data.length > 0 && (
        <Card className={stacked.card}>
          <Table className={stacked.table}>
            <TableHeader className={stacked.header}>
              <TableRow>
                <TableHead scope="col" className={stacked.head}>Progress</TableHead>
                <TableHead scope="col" className={stacked.head}>Application and projects</TableHead>
                <TableHead scope="col" className={stacked.head}>Service bundle</TableHead>
                <TableHead scope="col" className={stacked.head}>Submitted</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody className={stacked.body}>
              {data.map((r) => {
                const p = progress(r)
                return (
                  <TableRow key={r.id} className={stacked.row}>
                    <TableCell className={stacked.cell} data-label="Progress">
                      <div className="flex flex-wrap items-center gap-2" style={{ flexWrap: 'nowrap' }}>
                        <StackGlyph rec={r} />
                        <div>
                          <StatusPill status={r.status} />
                          <div className={sub}>{r.status === 'awaiting_approval' ? 'Waiting for approval' : r.status === 'rejected' || r.status === 'cancelled' ? 'Nothing was set up' : r.status === 'abandoned' ? 'Given up' : p.total > 0 ? `${p.done} of ${p.total} steps` : ''}</div>
                        </div>
                      </div>
                    </TableCell>
                    <TableCell className={stacked.cell} data-label="Application and projects">
                      <Link className={titleLink} to={`/requests/${r.id}`}>{r.application}</Link>
                      <div className={sub}>{listProjects(r.payload.projects.map((x) => x.name))}{r.requested_by !== me.email && !everyone ? ` · by ${r.requested_by}` : ''}{r.developer_email && !everyone ? ` · for ${r.developer_email}` : ''}</div>
                    </TableCell>
                    <TableCell className={stacked.cell} data-label="Service bundle">{r.service_bundle}</TableCell>
                    <TableCell className={stacked.cell} data-label="Submitted">
                      <span title={fullTime(r.created_at)}>{relativeTime(r.created_at)}</span>
                      {everyone && <div className={sub}>{r.requested_by}{r.developer_email ? ` for ${r.developer_email}` : ''}</div>}
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </Card>
      )}
    </>
  )
}
