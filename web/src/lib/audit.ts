import type { AuditEntry } from '../types'
import { driverTitle, kindLabel } from './drivers'
import { describeStep } from './steps'

const actions: Record<string, string> = {
  'auth.login': 'Signed in',
  'auth.lockout': 'Locked out after failed sign-ins',
  'auth.password_change': 'Changed their password',
  'auth.bootstrap_admin': 'Created the first administrator',
  'auth.password_reset_cli': 'Reset a password from the command line',
  'auth.settings': 'Changed a sign-in setting',
  'api_key.create': 'Created an API key',
  'api_key.revoke': 'Revoked an API key',
  'local_user.create': 'Created a user',
  'local_user.update': 'Changed a user',
  'local_user.reset_password': 'Reset a password',
  'local_user.delete': 'Deleted a user',
  'oidc_provider.create': 'Added a sign-in provider',
  'oidc_provider.update': 'Changed a sign-in provider',
  'oidc_provider.delete': 'Deleted a sign-in provider',
  'integration.create': 'Added an integration',
  'integration.update': 'Changed an integration',
  'integration.delete': 'Deleted an integration',
  'integration.validate': 'Checked a connection',
  'integration.token_renewed': 'Renewed a connection token',
  'service_bundle.create': 'Added a service bundle',
  'service_bundle.update': 'Changed a service bundle',
  'service_bundle.delete': 'Deleted a service bundle',
  'quota_tier.create': 'Added a quota tier',
  'quota_tier.update': 'Changed a quota tier',
  'quota_tier.delete': 'Deleted a quota tier',
  'application.create': 'Created an application',
  'application.member.add': 'Added an application member',
  'application.member.role': 'Changed a member’s role',
  'application.member.remove': 'Removed an application member',
  'application.member.leave': 'Left an application',
  'application.invitation.create': 'Invited someone to an application',
  'application.invitation.accept': 'Accepted an application invitation',
  'application.invitation.revoke': 'Withdrew an application invitation',
  'request.submit': 'Submitted a request',
  'request.approve': 'Approved a request',
  'request.reject': 'Rejected a request',
  'request.cancel': 'Withdrew a request',
  'request.release': 'Gave up a request',
  'request.retry': 'Retried a request',
  'request.succeeded': 'Request finished',
  'request.failed': 'Request failed',
  'notifications.test': 'Sent a test notification',
}

export const actionLabel = (action: string) => actions[action] ?? action

export interface Target {
  /** What kind of thing it is; empty when the action is not recognised. */
  kind: string
  name: string
  to?: string
}

export function describeTarget(e: AuditEntry): Target {
  if (!(e.action in actions)) return { kind: '', name: e.target }
  const group = e.action.split('.')[0] ?? ''
  if (group === 'request') {
    const name = e.application ? [e.application, (e.projects ?? []).join(', ')].filter(Boolean).join(' / ') : e.target
    return { kind: 'Request', name, to: `/requests/${e.target}` }
  }
  if (group === 'application') return { kind: 'Application', name: e.target, to: `/applications/${encodeURIComponent(e.target)}` }
  if (e.action === 'auth.settings') return { kind: 'Setting', name: e.target === 'local_login' ? 'Password sign-in' : e.target }
  const kinds: Record<string, string> = { auth: 'User', local_user: 'User', api_key: 'API key', oidc_provider: 'Sign-in provider', integration: 'Integration', service_bundle: 'Service bundle', quota_tier: 'Quota tier' }
  return { kind: kinds[group] ?? '', name: e.target }
}

const roles: Record<string, string> = { admin: 'Platform Admin', engineer: 'Platform Engineer', user: 'Developer', owner: 'Owner', member: 'Member' }
const role = (v: unknown) => roles[String(v)] ?? String(v)
const yesNo = (v: unknown) => (v ? 'yes' : 'no')
const list = (v: unknown) => (Array.isArray(v) ? v.join(', ') : String(v))

function stepName(key: string): string {
  const d = describeStep(key)
  return [d.label, d.project, d.env].filter(Boolean).join(' ')
}

// The order here is the order on screen: the database does not keep the order
// in which the fields were written.
const lines: Record<string, (v: unknown) => string> = {
  member: (v) => `Person: ${v}`,
  email: (v) => `E-mail: ${v}`,
  role: (v) => `Role: ${role(v)}`,
  from: (v) => `From: ${role(v)}`,
  to: (v) => `To: ${role(v)}`,
  disabled: (v) => `Disabled: ${yesNo(v)}`,
  enabled: (v) => `Enabled: ${yesNo(v)}`,
  created: (v) => `New account: ${yesNo(v)}`,
  kind: (v) => `Kind: ${Object.hasOwn(kindLabel, String(v)) ? kindLabel[v as keyof typeof kindLabel] : v}`,
  driver: (v) => `Product: ${driverTitle(String(v))}`,
  config_keys: (v) => `Settings saved: ${list(v)}`,
  ok: (v) => (v ? 'Connection works' : 'Connection failed'),
  until: (v) => `Locked until: ${new Date(String(v)).toLocaleString()}`,
  issuer: (v) => `Address: ${v}`,
  application: (v) => `Application: ${v}`,
  service_bundle: (v) => `Service bundle: ${v}`,
  projects: (v) => `Projects: ${v}`,
  expires: (v) => `Last day it works: ${v}`,
  needs_approval: (v) => `Needs approval: ${yesNo(v)}`,
  developer: (v) => `For: ${v}`,
  note: (v) => (v ? `Note: ${v}` : ''),
  left_in_place: (v) => (Array.isArray(v) && v.length ? `Left in place: ${v.map(String).map(stepName).join(', ')}` : ''),
}

/** The detail as short sentences; a field not listed above is shown as stored. */
export function detailLines(detail: unknown): string[] {
  if (detail == null) return []
  if (typeof detail !== 'object' || Array.isArray(detail)) return [JSON.stringify(detail)]
  const fields = detail as Record<string, unknown>
  const known = Object.keys(lines).filter((k) => Object.hasOwn(fields, k)).map((k) => lines[k]!(fields[k]))
  const unknown = Object.keys(fields).filter((k) => !Object.hasOwn(lines, k)).map((k) => `${k}: ${JSON.stringify(fields[k])}`)
  return [...known, ...unknown]
    .filter(Boolean)
}
