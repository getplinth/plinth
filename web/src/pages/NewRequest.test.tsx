import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'

// What the server sends an administrator: the whole blueprint from /blueprints,
// the short form from /blueprints?view=summary.
const full = { name: 'test', git_source: 'gitlab', environments: [{ name: 'dev', cluster: 'k8s' }] }
const summary = { name: 'test', environments: ['dev'], has_database: true, database_types: ['postgres'], has_registry: true, requires_approval: false }

vi.mock('../api', () => ({
  api: vi.fn(async (path: string) => {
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
})
