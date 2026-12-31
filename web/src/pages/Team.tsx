import { Link, useParams } from 'react-router-dom'
import { api } from '../api'
import { Banner, facts, pageHead } from '../components'
import { useLoad } from '../hooks'
import type { Team } from '../types'
import { inGit } from '../lib/git-words'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'

export function TeamPage() {
  const { name = '' } = useParams()
  const { data: team, error, loading } = useLoad((s) => api<Team>(`/applications/${name}`, { signal: s }), [name])

  if (loading && !team) return <p className="text-muted-foreground" role="status">Loading application…</p>
  if (error && !team) {
    return (
      <>
        <Link className="mb-2.5 inline-block text-[0.9rem] text-muted-foreground" to="/applications">← Applications</Link>
        <Banner title="This application could not be opened.">{' '}It may not exist, or you may have no request in it. {error}</Banner>
      </>
    )
  }
  if (!team) return null

  return (
    <>
      <Link className="mb-2.5 inline-block text-[0.9rem] text-muted-foreground" to="/applications">← Applications</Link>
      <div className={pageHead}>
        <div>
          <h1>{team.name}</h1>
          <p className={facts}>
            {!!team.git?.length && <span>{team.git.map(inGit).join(', ')}</span>}
            <span><b>{team.projects.length}</b> {team.projects.length === 1 ? 'project' : 'projects'}</span>
          </p>
        </div>
        <Button asChild variant="outline">
          <Link className="no-underline" to={`/?application=${team.name}`}>See this application&rsquo;s requests</Link>
        </Button>
      </div>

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
