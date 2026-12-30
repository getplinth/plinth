import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api } from '../api'
import { Banner, StackGlyph, StatusPill } from '../components'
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

const active = (list?: RequestRecord[]) => !!list?.some((r) => r.status === 'awaiting_approval' || r.status === 'pending' || r.status === 'running')

// On a narrow screen each row becomes a block, with the column name above each value.
const cell =
  'px-3.5 py-3 align-top whitespace-normal max-[720px]:block max-[720px]:py-1 max-[720px]:before:block max-[720px]:before:text-xs max-[720px]:before:tracking-wide max-[720px]:before:text-muted-foreground max-[720px]:before:uppercase max-[720px]:before:content-[attr(data-label)]'
const sub = 'text-sm text-muted-foreground'

export function RequestsPage() {
  const me = useMe()
  const [everyone, setEveryone] = useState(false)
  const [params, setParams] = useSearchParams()
  const team = params.get('team') ?? ''
  const { data: all, error, loading } = useLoad(
    (signal) => api<RequestRecord[]>(`/requests${everyone ? '?all=true' : ''}`, { signal }),
    [everyone],
    (list) => (active(list) ? 3000 : 0),
  )

  const data = team ? all?.filter((r) => r.tenant === team) : all

  return (
    <>
      <div className="page-head">
        <div>
          <h1>Requests</h1>
          <p className="sub">
            {team ? <>Requests of the team <b>{team}</b>. <Button variant="ghost" size="sm" onClick={() => setParams({})}>Show all</Button></> : everyone ? 'Every request on this platform.' : 'Your requests and those of your teams.'}
          </p>
        </div>
        <div className="actions">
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
      {loading && !data && <p className="muted" role="status">Loading requests…</p>}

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
        <Card className="gap-0 overflow-hidden py-0">
          <Table className="max-[720px]:block">
            <TableHeader className="bg-muted max-[720px]:hidden">
              <TableRow>
                <TableHead scope="col" className="px-3.5">Progress</TableHead>
                <TableHead scope="col" className="px-3.5">Team and projects</TableHead>
                <TableHead scope="col" className="px-3.5">Blueprint</TableHead>
                <TableHead scope="col" className="px-3.5">Submitted</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody className="max-[720px]:block">
              {data.map((r) => {
                const p = progress(r)
                return (
                  <TableRow key={r.id} className="max-[720px]:block max-[720px]:py-2">
                    <TableCell className={cell} data-label="Progress">
                      <div className="actions" style={{ flexWrap: 'nowrap' }}>
                        <StackGlyph rec={r} />
                        <div>
                          <StatusPill status={r.status} />
                          <div className={sub}>{r.status === 'awaiting_approval' ? 'Waiting for an administrator' : r.status === 'rejected' || r.status === 'cancelled' ? 'Nothing was set up' : r.status === 'abandoned' ? 'Given up' : p.total > 0 ? `${p.done} of ${p.total} steps` : ''}</div>
                        </div>
                      </div>
                    </TableCell>
                    <TableCell className={cell} data-label="Team and projects">
                      <Link className="font-semibold text-foreground no-underline hover:underline" to={`/requests/${r.id}`}>{r.tenant}</Link>
                      <div className={sub}>{listProjects(r.payload.projects.map((x) => x.name))}{r.requested_by !== me.email && !everyone ? ` · by ${r.requested_by}` : ''}{r.developer_email && !everyone ? ` · for ${r.developer_email}` : ''}</div>
                    </TableCell>
                    <TableCell className={cell} data-label="Blueprint">{r.blueprint}</TableCell>
                    <TableCell className={cell} data-label="Submitted">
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
