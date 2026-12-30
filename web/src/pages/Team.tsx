import { useCallback, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api } from '../api'
import { Banner, ConfirmButton, ErrorBanner, Field, facts, pageHead } from '../components'
import { useAction, useLoad } from '../hooks'
import { fullTime, relativeTime, sentence } from '../lib/format'
import { useMe } from '../session'
import type { Invitation, Team, TeamMember, TeamRole } from '../types'
import { RoleChip } from './Teams'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Input } from '@/ui/input'
import { NativeSelect, NativeSelectOption } from '@/ui/native-select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { stacked, sub } from '../table-styles'

function AddMember({ team, onAdded }: { team: string; onAdded: () => void }) {
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<TeamRole>('member')
  const [done, setDone] = useState('')
  const mailed = !!useMe().notify_email
  const sendFn = useCallback(async () => {
    const sent = email.trim()
    const res = await api<TeamMember | Invitation>(`/tenants/${team}/members`, { method: 'POST', body: { email: sent, role } })
    // An invitation (it has an expiry) means the person has not signed in yet.
    setDone(
      res && 'expires_at' in res
        ? `${sent} has not signed in to Plinth yet. They are invited and join automatically when they sign in with this address. ${
            mailed ? 'They have been sent an e-mail.' : 'Plinth does not send e-mail here, so tell them.'
          }`
        : `${sent} was added.`,
    )
    setEmail('')
    onAdded()
  }, [team, email, role, onAdded, mailed])
  const add = useAction(sendFn)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setDone('')
    if (email.trim()) await add.run()
  }
  return (
    <form className="mb-4" onSubmit={submit} noValidate>
    <Card>
      <CardHeader>
        <CardTitle role="heading" aria-level={2}>Add someone</CardTitle>
      </CardHeader>
      <CardContent>
      <p className="mb-3 text-sm text-muted-foreground">
        Use the e-mail address they sign in with. If they have not signed in to Plinth yet, they are invited and join the first time they sign in with a verified address.
      </p>
      <ErrorBanner message={add.error} details={add.details} />
      {done && <Banner kind="info">{done}</Banner>}
      <div className="grid gap-x-3.5 sm:grid-cols-2">
        <Field id="member-email" label="E-mail address">
          <Input id="member-email" type="text" inputMode="email" autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="name@example.com" />
        </Field>
        <Field id="member-role" label="Role" hint={role === 'owner' ? 'Owners also manage the team and its people.' : 'Members request projects and retry the team’s requests.'}>
          <NativeSelect className="w-full" id="member-role" value={role} onChange={(e) => setRole(e.target.value as TeamRole)}>
            <NativeSelectOption value="member">Member</NativeSelectOption>
            <NativeSelectOption value="owner">Owner</NativeSelectOption>
          </NativeSelect>
        </Field>
      </div>
      <Button type="submit" disabled={add.busy || !email.trim()}>{add.busy ? 'Adding…' : 'Add to team'}</Button>
      </CardContent>
    </Card>
    </form>
  )
}

function InvitationRow({ team, inv, onChanged }: { team: string; inv: Invitation; onChanged: () => void }) {
  const revokeFn = useCallback(async () => {
    await api(`/tenants/${team}/invitations/${inv.id}`, { method: 'DELETE' })
    onChanged()
  }, [team, inv.id, onChanged])
  const revoke = useAction(revokeFn)
  return (
    <TableRow className={stacked.row}>
      <TableCell className={stacked.cell} data-label="Invited">
        <span className="font-semibold">{inv.email}</span>
        <div className={sub} title={fullTime(inv.created_at)}>
          {inv.invited_by ? `invited by ${inv.invited_by}, ` : 'invited '}{relativeTime(inv.created_at)}; expires {fullTime(inv.expires_at)}
        </div>
      </TableCell>
      <TableCell className={stacked.cell} data-label="Role"><RoleChip role={inv.role} /></TableCell>
      <TableCell className={stacked.cell} data-label="Actions">
        <ConfirmButton label="Revoke" confirmLabel="Confirm revoke" disabled={revoke.busy} onConfirm={() => void revoke.run()} />
        {revoke.error && <p className="mt-1.5 mb-0 text-sm font-medium text-destructive" role="alert">{sentence(revoke.error)}</p>}
      </TableCell>
    </TableRow>
  )
}

function MemberRow({ team, m, canManage, selfId, onChanged, onLeft }: { team: string; m: TeamMember; canManage: boolean; selfId: string; onChanged: () => void; onLeft: () => void }) {
  const self = m.user_id === selfId
  const roleFn = useCallback(
    async (role: TeamRole) => {
      await api(`/tenants/${team}/members/${m.user_id}`, { method: 'PUT', body: { role } })
      onChanged()
    },
    [team, m.user_id, onChanged],
  )
  const setRole = useAction(roleFn)
  const removeFn = useCallback(async () => {
    await api(`/tenants/${team}/members/${m.user_id}`, { method: 'DELETE' })
    if (self) onLeft()
    else onChanged()
  }, [team, m.user_id, self, onChanged, onLeft])
  const remove = useAction(removeFn)
  const problem = setRole.error ?? remove.error

  return (
    <TableRow className={stacked.row}>
      <TableCell className={stacked.cell} data-label="Person">
        <span className="font-semibold">{m.email}</span> {self && <span className="text-muted-foreground">(you)</span>}
        {m.added_by && <div className={sub} title={fullTime(m.added_at)}>added by {m.added_by}, {relativeTime(m.added_at)}</div>}
      </TableCell>
      <TableCell className={stacked.cell} data-label="Role">
        {canManage ? (
          <NativeSelect aria-label={`Role of ${m.email}`} value={m.role} disabled={setRole.busy} onChange={(e) => void setRole.run(e.target.value as TeamRole)}>
            <NativeSelectOption value="member">Member</NativeSelectOption>
            <NativeSelectOption value="owner">Owner</NativeSelectOption>
          </NativeSelect>
        ) : (
          <RoleChip role={m.role} />
        )}
      </TableCell>
      <TableCell className={stacked.cell} data-label="Actions">
        {self ? (
          <ConfirmButton label="Leave team" confirmLabel="Confirm leave" disabled={remove.busy} onConfirm={() => void remove.run()} />
        ) : canManage ? (
          <ConfirmButton label="Remove" confirmLabel="Confirm remove" disabled={remove.busy} onConfirm={() => void remove.run()} />
        ) : null}
        {problem && <p className="mt-1.5 mb-0 text-sm font-medium text-destructive" role="alert">{sentence(problem)}</p>}
      </TableCell>
    </TableRow>
  )
}

export function TeamPage() {
  const { name = '' } = useParams()
  const me = useMe()
  const navigate = useNavigate()
  const { data: team, error, loading, reload } = useLoad((s) => api<Team>(`/tenants/${name}`, { signal: s }), [name])
  const left = useCallback(() => navigate('/teams'), [navigate])

  if (loading && !team) return <p className="text-muted-foreground" role="status">Loading team…</p>
  if (error && !team) {
    return (
      <>
        <Link className="mb-2.5 inline-block text-[0.9rem] text-muted-foreground" to="/teams">← Teams</Link>
        <Banner title="This team could not be opened.">{' '}It may not exist, or you may not be in it. {error}</Banner>
      </>
    )
  }
  if (!team) return null

  const canManage = me.role === 'admin' || team.role === 'owner'
  const owners = (team.members ?? []).filter((m) => m.role === 'owner').length

  return (
    <>
      <Link className="mb-2.5 inline-block text-[0.9rem] text-muted-foreground" to="/teams">← Teams</Link>
      <div className={pageHead}>
        <div>
          <h1>{team.name}</h1>
          <p className={facts}>
            <span>Your role <b>{team.role ? (team.role === 'owner' ? 'Owner' : 'Member') : 'Administrator (not a member)'}</b></span>
            <span><b>{team.member_count}</b> {team.member_count === 1 ? 'person' : 'people'}</span>
            <span><b>{team.projects.length}</b> {team.projects.length === 1 ? 'project' : 'projects'}</span>
          </p>
        </div>
        <Button asChild variant="outline">
          <Link className="no-underline" to={`/?team=${team.name}`}>See this team&rsquo;s requests</Link>
        </Button>
      </div>

      {owners === 1 && canManage && (
        <Banner kind="info" title="This team has one owner.">{' '}A team always keeps at least one owner. Make someone else an owner before the current one leaves or steps down.</Banner>
      )}

      <Card className={stacked.card}>
        <Table className={stacked.table}>
          <TableHeader className={stacked.header}>
            <TableRow className={stacked.row}><TableHead scope="col" className={stacked.head}>Person</TableHead><TableHead scope="col" className={stacked.head}>Role</TableHead><TableHead scope="col" className={stacked.head}>Actions</TableHead></TableRow>
          </TableHeader>
          <TableBody className={stacked.body}>
            {(team.members ?? []).map((m) => (
              <MemberRow key={m.user_id} team={team.name} m={m} canManage={canManage} selfId={me.id} onChanged={reload} onLeft={left} />
            ))}
          </TableBody>
        </Table>
      </Card>

      {canManage && (team.invitations ?? []).length > 0 && (
        <Card className={stacked.card}>
          <h2 className="p-4 text-base font-medium">Invited, not joined yet</h2>
          <Table className={stacked.table}>
            <TableHeader className={stacked.header}>
              <TableRow className={stacked.row}><TableHead scope="col" className={stacked.head}>Invited</TableHead><TableHead scope="col" className={stacked.head}>Role</TableHead><TableHead scope="col" className={stacked.head}>Actions</TableHead></TableRow>
            </TableHeader>
            <TableBody className={stacked.body}>
              {(team.invitations ?? []).map((inv) => (
                <InvitationRow key={inv.id} team={team.name} inv={inv} onChanged={reload} />
              ))}
            </TableBody>
          </Table>
        </Card>
      )}

      {canManage && <AddMember team={team.name} onAdded={reload} />}

      <Card>
        <CardHeader>
          <CardTitle role="heading" aria-level={2}>Projects</CardTitle>
        </CardHeader>
        <CardContent>
          {team.projects.length === 0 ? (
            <p className="text-muted-foreground m-0">No projects yet. <Link to="/new">Request one</Link>.</p>
          ) : (
            <ul className="m-0 grid list-none gap-2 p-0">
              {team.projects.map((p) => (
                <li key={p} className="border-l-2 pl-2.5"><strong>{p}</strong> <span className="font-mono text-[0.86em] text-muted-foreground">{team.name}-{p}</span></li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>
    </>
  )
}
