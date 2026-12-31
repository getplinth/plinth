import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

const calls: string[] = []
const saved: unknown[] = []
const bundle: { name: string; git_source: string; environments: { name: string; cluster: string; database?: string }[] } = { name: 'test', git_source: 'gitlab', environments: [{ name: 'dev', cluster: 'k8s' }, { name: 'prod', cluster: 'k8s' }] }

vi.mock('../api', () => ({
  api: vi.fn(async (path: string, opts: { method?: string; body?: unknown } = {}) => {
    calls.push(`${opts.method ?? 'GET'} ${path}`)
    if (opts.method === 'POST' || opts.method === 'PUT') saved.push(opts.body)
    if (path === '/service-bundles') return [bundle]
    return [{ kind: 'gitsource', name: 'gitlab' }, { kind: 'cluster', name: 'k8s' }]
  }),
  messageOf: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import { BlueprintsPage } from './Blueprints'

describe('service bundles', () => {
  it('will not save two environments on one cluster', async () => {
    render(<BlueprintsPage />)
    await userEvent.click(await screen.findByRole('button', { name: 'Edit' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Environments “dev” and “prod” both use cluster “k8s”')
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(calls.filter((c) => c.startsWith('PUT'))).toEqual([])
  })

  it('will not save two environments on one database server', async () => {
    bundle.environments = [{ name: 'dev', cluster: 'k8s', database: 'pg' }, { name: 'prod', cluster: 'k8s-prod', database: 'pg' }]
    render(<BlueprintsPage />)
    await userEvent.click(await screen.findByRole('button', { name: 'Edit' }))
    expect(screen.getByRole('alert')).toHaveTextContent('both use database server “pg”')
  })

  it('saves a description', async () => {
    bundle.environments = [{ name: 'dev', cluster: 'k8s' }]
    const user = userEvent.setup()
    render(<BlueprintsPage />)
    await user.click(await screen.findByRole('button', { name: 'Edit' }))
    await user.type(screen.getByLabelText(/Description/), 'Web apps')
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    await vi.waitFor(() => expect(saved).toHaveLength(1))
    expect(saved[0]).toMatchObject({ description: 'Web apps' })
  })
})
