import { describe, expect, it } from 'vitest'
import type { AuditEntry } from '../types'
import { actionLabel, describeTarget, detailLines } from './audit'

const entry = (action: string, target: string, extra: Partial<AuditEntry> = {}): AuditEntry => ({ id: 1, at: '2026-01-01T00:00:00Z', actor: 'a@example.test', action, target, ...extra })

describe('audit log wording', () => {
  it('names a request by its team and projects, and links to it', () => {
    const t = describeTarget(entry('request.approve', 'abc', { application: 'payments', projects: ['checkout', 'ledger'] }))
    expect(t).toEqual({ kind: 'Request', name: 'payments / checkout, ledger', to: '/requests/abc' })
    expect(actionLabel('request.approve')).toBe('Approved a request')
  })

  it('says what kind of thing was changed', () => {
    expect(describeTarget(entry('local_user.create', 'dana'))).toEqual({ kind: 'User', name: 'dana' })
    expect(describeTarget(entry('application.member.add', 'payments'))).toEqual({ kind: 'Application', name: 'payments', to: '/applications/payments' })
    expect(describeTarget(entry('auth.settings', 'local_login')).name).toBe('Password sign-in')
  })

  it('writes the detail as short lines', () => {
    expect(detailLines({ role: 'user' })).toEqual(['Role: Developer'])
    expect(detailLines({ note: '' })).toEqual([])
    expect(detailLines({ note: 'cleaned up', left_in_place: ['git/repo/app', 'cluster/app/dev'] })).toEqual(['Note: cleaned up', 'Left in place: Repository app, Namespace app dev'])
  })

  it('keeps its own order, whatever order the database returns', () => {
    expect(detailLines({ to: 'owner', from: 'member', member: 'dana@example.test' })).toEqual(['Person: dana@example.test', 'From: Member', 'To: Owner'])
    expect(detailLines({ kind: 'gitsource', driver: 'gitlab' })).toEqual(['Kind: Git hosting', 'Product: GitLab'])
  })

  it('shows anything it does not know as it was stored', () => {
    expect(actionLabel('widget.spin')).toBe('widget.spin')
    expect(describeTarget(entry('widget.spin', 'x1'))).toEqual({ kind: '', name: 'x1' })
    expect(detailLines({ speed: 3, constructor: 'y' })).toEqual(['speed: 3', 'constructor: "y"'])
  })
})
