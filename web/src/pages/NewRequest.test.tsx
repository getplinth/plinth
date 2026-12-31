import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'

// What the server sends an administrator: the whole blueprint from /service-bundles,
// the short form from /service-bundles?view=summary.
const full = { name: 'test', git_source: 'gitlab', environments: [{ name: 'dev', cluster: 'k8s' }] }
const summary = { name: 'test', description: 'Web apps with a database', git_driver: 'gitlab', registry_driver: 'acr', environments: ['dev'], has_database: true, database_types: ['postgres'], has_registry: true, has_template: true, requires_approval: false }

const sent: unknown[] = []
const checked: unknown[] = []
let role = 'admin'
vi.mock('../session', () => ({ useMe: () => ({ id: 'u', email: 'u@example.test', role }) }))

vi.mock('../api', () => ({
  api: vi.fn(async (path: string, opts: { body?: unknown } = {}) => {
    if (path === '/requests/check') {
      checked.push(opts.body)
      const { projects } = opts.body as { projects: { name: string }[] }
      return projects[0]!.name === 'used' ? { status: 'taken', message: 'namespace demo-used exists' } : { status: 'available' }
    }
    if (path === '/requests') {
      sent.push(opts.body)
      return { id: '1' }
    }
    if (path === '/service-bundles') return [full]
    if (path === '/service-bundles?view=summary') return [summary]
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
    expect(screen.getByText('Web apps with a database')).toBeInTheDocument()
  })

  it('lists what the service bundle creates when asked', async () => {
    const user = userEvent.setup()
    render(<MemoryRouter><NewRequestPage /></MemoryRouter>)
    const info = await screen.findByRole('button', { name: 'What is in this service bundle' })
    expect(screen.queryByText('GitLab repository')).not.toBeInTheDocument()
    await user.click(info)
    expect(screen.getByText('GitLab repository')).toBeInTheDocument()
    expect(screen.getByText('a namespace in dev')).toBeInTheDocument()
    await user.keyboard('{Escape}')
    expect(screen.queryByText('GitLab repository')).not.toBeInTheDocument()
  })

  it('can leave out the template', async () => {
    const user = userEvent.setup()
    render(<MemoryRouter><NewRequestPage /></MemoryRouter>)
    const box = await screen.findByRole('checkbox', { name: /Start from the template/ })
    expect(box).toBeChecked()
    await user.click(box)
    await user.type(screen.getByLabelText('Group name'), 'demo')
    await user.type(screen.getByLabelText('Project name'), 'hello')
    await user.click(screen.getByRole('button', { name: /request/i }))
    await vi.waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]).toMatchObject({ projects: [{ name: 'hello', skip_template: true }] })
  })

  it('lets a platform engineer name the developer', async () => {
    role = 'engineer'
    sent.length = 0
    const user = userEvent.setup()
    render(<MemoryRouter><NewRequestPage /></MemoryRouter>)
    await user.type(await screen.findByLabelText(/Developer's email/), 'dana@example.test')
    await user.type(screen.getByLabelText('Group name'), 'demo')
    await user.type(screen.getByLabelText('Project name'), 'hello')
    await user.click(screen.getByRole('button', { name: /request/i }))
    await vi.waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]).toMatchObject({ developer_email: 'dana@example.test' })
  })

  it('uses the words of the Git host of the chosen bundle', async () => {
    summary.git_driver = 'gitea'
    const user = userEvent.setup()
    render(<MemoryRouter><NewRequestPage /></MemoryRouter>)
    await user.type(await screen.findByLabelText('Organization name'), 'shop')
    await user.type(screen.getByLabelText('Project name'), 'front')
    expect(screen.getByText(/Creates organization/)).toHaveTextContent('Creates organization shop, project front in Gitea')
    summary.git_driver = 'gitlab'
  })

  it('says whether a name is free once typing stops', async () => {
    checked.length = 0
    const user = userEvent.setup()
    render(<MemoryRouter><NewRequestPage /></MemoryRouter>)
    await screen.findByText(/Sets up dev/)
    await user.type(screen.getByLabelText('Project name'), 'hello')
    await user.type(screen.getByLabelText('Group name'), 'demo')
    expect(await screen.findByText('Available', {}, { timeout: 3000 })).toBeInTheDocument()
    expect(checked).toHaveLength(1) // not one per letter
    expect(checked[0]).toMatchObject({ service_bundle: 'test', application: 'demo', projects: [{ name: 'hello' }] })

    await user.clear(screen.getByLabelText('Project name'))
    await user.type(screen.getByLabelText('Project name'), 'used')
    expect(screen.queryByText('Available')).not.toBeInTheDocument()
    expect(await screen.findByText('Already taken: namespace demo-used exists', {}, { timeout: 3000 })).toBeInTheDocument()
  })

  it('does not offer that to anyone else', async () => {
    role = 'user'
    render(<MemoryRouter><NewRequestPage /></MemoryRouter>)
    await screen.findByText(/Sets up dev/)
    expect(screen.queryByLabelText(/Developer's email/)).not.toBeInTheDocument()
  })
})
