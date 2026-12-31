import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Team } from '../types'

const calls: string[] = []
let teams: Team[] = []
let me: { id: string; email: string; role: 'user' | 'admin' } = { id: 'u-alice', email: 'alice@example.test', role: 'user' }

vi.mock('../api', () => ({
  api: vi.fn(async (path: string) => {
    calls.push(path)
    if (path === '/applications' || path === '/applications?all=true') return teams
    const found = teams.find((t) => path === `/applications/${t.name}`)
    if (!found) throw new Error('not found')
    return found
  }),
  messageOf: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))
vi.mock('../session', () => ({ useMe: () => me }))

import { TeamPage } from './Team'
import { TeamsPage } from './Teams'

const open = (path: string) =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/applications" element={<TeamsPage />} />
        <Route path="/applications/:name" element={<TeamPage />} />
      </Routes>
    </MemoryRouter>,
  )

beforeEach(() => {
  calls.length = 0
  me = { id: 'u-alice', email: 'alice@example.test', role: 'user' }
  teams = [{ name: 'payments', projects: ['checkout'], git: ['gitlab'], created_at: new Date().toISOString() }]
})

describe('teams', () => {
  it('says whether each is a group or an organization in Git', async () => {
    teams = [...teams, { name: 'gtest', projects: ['front'], git: ['gitea'], created_at: new Date().toISOString() }]
    open('/applications')
    expect(await screen.findByText('GitLab group')).toBeInTheDocument()
    expect(screen.getByText('Gitea organization')).toBeInTheDocument()
  })

  it('lists teams with their projects, without people or roles', async () => {
    open('/applications')
    expect(await screen.findByRole('link', { name: 'payments' })).toBeInTheDocument()
    expect(screen.getByText('checkout')).toBeInTheDocument()
    expect(screen.queryByText(/your role|people/i)).not.toBeInTheDocument()
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
  })

  it('lets an administrator list every team', async () => {
    me = { ...me, role: 'admin' }
    open('/applications')
    await userEvent.click(await screen.findByRole('checkbox', { name: 'Show every application' }))
    expect(calls).toContain('/applications?all=true')
  })

  it('shows a team as its projects, with nobody to manage', async () => {
    open('/applications/payments')
    expect(await screen.findByRole('heading', { name: 'payments' })).toBeInTheDocument()
    expect(screen.getByText('checkout')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /add|remove|leave/i })).not.toBeInTheDocument()
  })

  it('says when a team cannot be opened', async () => {
    open('/applications/secret')
    expect(await screen.findByText('This application could not be opened.')).toBeInTheDocument()
  })
})
