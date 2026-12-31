import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

const calls: string[] = []
const bundle = { name: 'test', git_source: 'gitlab', environments: [{ name: 'dev', cluster: 'k8s' }, { name: 'prod', cluster: 'k8s' }] }

vi.mock('../api', () => ({
  api: vi.fn(async (path: string, opts: { method?: string } = {}) => {
    calls.push(`${opts.method ?? 'GET'} ${path}`)
    if (path === '/blueprints') return [bundle]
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
})
