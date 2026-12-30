import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'

// What the server sends an administrator: the whole blueprint from /blueprints,
// the short form from /blueprints?view=summary.
const full = { name: 'test', git_source: 'gitlab', environments: [{ name: 'dev', cluster: 'k8s' }] }
const summary = { name: 'test', environments: ['dev'], has_database: true, database_types: ['postgres'], has_registry: true, has_template: true, requires_approval: false }

const sent: unknown[] = []

vi.mock('../api', () => ({
  api: vi.fn(async (path: string, opts: { body?: unknown } = {}) => {
    if (path === '/requests') {
      sent.push(opts.body)
      return { id: '1' }
    }
    if (path === '/blueprints') return [full]
    if (path === '/blueprints?view=summary') return [summary]
    if (path === '/quota-tiers') return {}
    return []
  }),
  messageOf: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import { NewRequestPage } from './NewRequest'

describe('new request page', () => {
  it('opens for an administrator when there is a blueprint', async () => {
    render(<MemoryRouter><NewRequestPage /></MemoryRouter>)
    expect(await screen.findByText(/Sets up dev, with a container registry/)).toBeInTheDocument()
  })

  it('can leave out the template', async () => {
    const user = userEvent.setup()
    render(<MemoryRouter><NewRequestPage /></MemoryRouter>)
    const box = await screen.findByRole('checkbox', { name: /Start from the template/ })
    expect(box).toBeChecked()
    await user.click(box)
    await user.type(screen.getByLabelText('Team name'), 'demo')
    await user.type(screen.getByLabelText('Project name'), 'hello')
    await user.click(screen.getByRole('button', { name: /request/i }))
    await vi.waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]).toMatchObject({ projects: [{ name: 'hello', skip_template: true }] })
  })
})
