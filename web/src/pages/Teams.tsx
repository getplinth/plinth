import { useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { Banner, pageHead, pageSub } from '../components'
import { useLoad } from '../hooks'
import { useMe } from '../session'
import type { Team } from '../types'
import { Badge } from '@/ui/badge'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Checkbox } from '@/ui/checkbox'
import { Label } from '@/ui/label'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { stacked, titleLink } from '../table-styles'

export const roleLabel = { owner: 'Owner', member: 'Member', '': 'Administrator view' } as const

export function RoleChip({ role }: { role: Team['role'] }) {
  return <Badge variant={role === 'owner' ? 'secondary' : 'outline'}>{roleLabel[role]}</Badge>
}

export function TeamsPage() {
  const me = useMe()
  const [everyone, setEveryone] = useState(false)
  const { data, error, loading } = useLoad((s) => api<Team[]>(`/tenants${everyone ? '?all=true' : ''}`, { signal: s }), [everyone])

  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Teams</h1>
          <p className={pageSub}>{everyone ? 'Every team on this platform.' : 'The teams you belong to. Members request projects together and see each other’s requests.'}</p>
        </div>
        {me.role === 'admin' && (
          <div className="flex items-center gap-2">
            <Checkbox id="every-team" checked={everyone} onCheckedChange={(v) => setEveryone(v === true)} />
            <Label htmlFor="every-team">Show every team</Label>
          </div>
        )}
      </div>

      {error && <Banner title="Could not load teams.">{' '}{error}</Banner>}
      {loading && !data && <p className="text-muted-foreground" role="status">Loading teams…</p>}

      {data && data.length === 0 && (
        <Card className="items-center text-center">
          <CardHeader className="w-full">
            <CardTitle role="heading" aria-level={2}>You are not in a team yet</CardTitle>
          </CardHeader>
          <CardContent className="grid justify-items-center gap-3 text-muted-foreground">
            <p className="m-0">
              Request a project to create a team and become its owner. To join an existing team, ask one of its owners to add you.
              They only need the e-mail address you sign in with: if you have not signed in yet, you join automatically the first time you do.
            </p>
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
                <TableHead scope="col" className={stacked.head}>Team</TableHead>
                <TableHead scope="col" className={stacked.head}>Your role</TableHead>
                <TableHead scope="col" className={stacked.head}>People</TableHead>
                <TableHead scope="col" className={stacked.head}>Projects</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody className={stacked.body}>
              {data.map((t) => (
                <TableRow key={t.name} className={stacked.row}>
                  <TableCell className={stacked.cell} data-label="Team"><Link className={titleLink} to={`/teams/${t.name}`}>{t.name}</Link></TableCell>
                  <TableCell className={stacked.cell} data-label="Your role"><RoleChip role={t.role} /></TableCell>
                  <TableCell className={stacked.cell} data-label="People">{t.member_count}</TableCell>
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
