import { useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { Banner, pageHead, pageSub } from '../components'
import { useLoad } from '../hooks'
import { useMe } from '../session'
import type { Team } from '../types'
import { inGit } from '../lib/git-words'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Checkbox } from '@/ui/checkbox'
import { Label } from '@/ui/label'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { stacked, titleLink } from '../table-styles'

export function TeamsPage() {
  const me = useMe()
  const [everyone, setEveryone] = useState(false)
  const { data, error, loading } = useLoad((s) => api<Team[]>(`/applications${everyone ? '?all=true' : ''}`, { signal: s }), [everyone])

  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Applications</h1>
          <p className={pageSub}>{everyone ? 'Every application on this platform.' : 'The applications you have requested projects in.'}</p>
        </div>
        {me.role === 'admin' && (
          <div className="flex items-center gap-2">
            <Checkbox id="every-team" checked={everyone} onCheckedChange={(v) => setEveryone(v === true)} />
            <Label htmlFor="every-team">Show every application</Label>
          </div>
        )}
      </div>

      {error && <Banner title="Could not load applications.">{' '}{error}</Banner>}
      {loading && !data && <p className="text-muted-foreground" role="status">Loading applications…</p>}

      {data && data.length === 0 && (
        <Card className="items-center text-center">
          <CardHeader className="w-full">
            <CardTitle role="heading" aria-level={2}>No applications yet</CardTitle>
          </CardHeader>
          <CardContent className="grid justify-items-center gap-3 text-muted-foreground">
            <p className="m-0">An application is a name that projects are grouped under. Request a project to use one.</p>
            <Button asChild>
              <Link className="no-underline" to="/new">Request a project</Link>
            </Button>
          </CardContent>
        </Card>
      )}

      {data && data.length > 0 && (
        <Card className={stacked.card}>
          <Table className={stacked.table}>
            <TableHeader className={stacked.header}>
              <TableRow className={stacked.row}>
                <TableHead scope="col" className={stacked.head}>Application</TableHead>
                <TableHead scope="col" className={stacked.head}>In Git</TableHead>
                <TableHead scope="col" className={stacked.head}>Projects</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody className={stacked.body}>
              {data.map((t) => (
                <TableRow key={t.name} className={stacked.row}>
                  <TableCell className={stacked.cell} data-label="Application"><Link className={titleLink} to={`/applications/${t.name}`}>{t.name}</Link></TableCell>
                  <TableCell className={stacked.cell} data-label="In Git">{t.git?.length ? t.git.map(inGit).join(', ') : <span className="text-muted-foreground">nothing yet</span>}</TableCell>
                  <TableCell className={stacked.cell} data-label="Projects">{t.projects.length > 0 ? t.projects.join(', ') : <span className="text-muted-foreground">none yet</span>}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>
      )}
    </>
  )
}
