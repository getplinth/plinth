import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiKeysPage } from './ApiKeys'

const calls: { path: string; method?: string; body?: unknown }[] = []
let keys: object[] = []

vi.mock('../api', () => ({
  api: vi.fn(async (path: string, init?: { method?: string; body?: unknown }) => {
    calls.push({ path, method: init?.method, body: init?.body })
    if (init?.method === 'POST') return { id: 'k2', name: 'ticketing', key: 'the-new-key', created_at: new Date().toISOString(), expires_at: '2099-01-01T23:59:59Z' }
    if (init?.method === 'DELETE') return undefined
    return keys
  }),
}))

beforeEach(() => {
  calls.length = 0
  keys = [{ id: 'k1', name: 'old-tool', created_at: new Date().toISOString(), expires_at: '2099-01-01T23:59:59Z' }]
})

describe('API keys', () => {
  it('shows a new key once', async () => {
    render(<ApiKeysPage />)
    await userEvent.click(screen.getByRole('button', { name: 'New API key' }))
    await userEvent.type(screen.getByLabelText('Name'), 'ticketing')
    await userEvent.click(screen.getByRole('button', { name: 'Create key' }))
    expect(await screen.findByText('the-new-key')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toMatchObject({ name: 'ticketing', expires_on: expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/) })
    await userEvent.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.queryByText('the-new-key')).not.toBeInTheDocument()
  })

  it('revokes only after confirming', async () => {
    render(<ApiKeysPage />)
    await userEvent.click(await screen.findByRole('button', { name: 'Revoke' }))
    expect(calls.some((c) => c.method === 'DELETE')).toBe(false)
    await userEvent.click(screen.getByRole('button', { name: 'Confirm revoke' }))
    expect(calls.find((c) => c.method === 'DELETE')?.path).toBe('/api-keys/k1')
  })
})
