import { useCallback, useState } from 'react'
import { api } from '../api'
import { Banner, Empty, ErrorBanner, facts, pageHead, pageSub } from '../components'
import { useAction, useLoad } from '../hooks'
import { fullTime, relativeTime, sentence } from '../lib/format'
import type { NotificationStatus } from '../types'
import { Badge } from '@/ui/badge'
import { Button } from '@/ui/button'
import { Card } from '@/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { stacked, sub } from '../table-styles'

const eventLabel: Record<string, string> = {
  'invitation.created': 'Team invitation',
  'request.awaiting_approval': 'Approval needed',
  'request.approved': 'Request approved',
  'request.rejected': 'Request rejected',
  'request.succeeded': 'Request done',
  'request.failed': 'Request failed',
  'request.abandoned': 'Request given up',
  test: 'Test message',
}

const stateLabel = { waiting: 'Waiting', sent: 'Sent', failed: 'Gave up' } as const

export function NotificationsPage() {
  const status = useLoad((s) => api<NotificationStatus>('/notifications', { signal: s }), [], (d) => (d?.recent.some((n) => n.state === 'waiting') ? 3000 : 0))
  const [queued, setQueued] = useState(false)
  const testFn = useCallback(async () => {
    setQueued(false)
    await api('/notifications/test', { method: 'POST' })
    setQueued(true)
    status.reload()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [status.reload])
  const test = useAction(testFn)
  const d = status.data
  const off = d && !d.email && !d.webhook

  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Notifications</h1>
          <p className={pageSub}>Plinth tells people about invitations, approvals and finished or failed requests, by e-mail and to a webhook.</p>
        </div>
        {d && !off && <Button disabled={test.busy} onClick={() => void test.run()}>{test.busy ? 'Sending…' : 'Send a test message'}</Button>}
      </div>
      {status.error && <Banner title="Could not load notifications.">{' '}{status.error}</Banner>}
      <ErrorBanner message={test.error} details={test.details} />
      {queued && <Banner kind="info" title="Test message queued.">{' '}The e-mail goes to your address. Check the list below for the outcome.</Banner>}
      {off && (
        <Empty title="Notifications are off">
          <p>Set <code>PLINTH_SMTP_HOST</code> for e-mail or <code>PLINTH_WEBHOOK_URL</code> for a webhook (Helm: <code>notifications.smtp</code> and <code>notifications.webhook</code>), then restart Plinth.</p></Empty>
      )}
      {d && !off && (
        <p className={facts}>
          <span>E-mail <b>{d.email ? 'on' : 'off'}</b></span>
          <span>Webhook <b>{d.webhook ? 'on' : 'off'}</b></span>
        </p>
      )}
      {d && !off && d.recent.length === 0 && <Empty title="Nothing sent yet"><p>Messages appear here as people are invited and requests move.</p></Empty>}
      {d && d.recent.length > 0 && (
        <Card className={stacked.card}>
          <Table className={stacked.table}>
            <TableHeader className={stacked.header}>
              <TableRow className={stacked.row}><TableHead scope="col" className={stacked.head}>What</TableHead><TableHead scope="col" className={stacked.head}>Channel</TableHead><TableHead scope="col" className={stacked.head}>To</TableHead><TableHead scope="col" className={stacked.head}>State</TableHead><TableHead scope="col" className={stacked.head}>When</TableHead></TableRow>
            </TableHeader>
            <TableBody className={stacked.body}>
              {d.recent.map((n) => (
                <TableRow key={n.id} className={stacked.row}>
                  <TableCell className={stacked.cell} data-label="What">{eventLabel[n.event] ?? n.event}</TableCell>
                  <TableCell className={stacked.cell} data-label="Channel">{n.channel === 'email' ? 'E-mail' : 'Webhook'}</TableCell>
                  <TableCell className={stacked.cell} data-label="To">{n.recipient || <span className="text-muted-foreground">webhook</span>}</TableCell>
                  <TableCell className={stacked.cell} data-label="State">
                    <Badge variant={n.state === 'failed' ? 'destructive' : n.state === 'sent' ? 'secondary' : 'outline'}>{stateLabel[n.state]}</Badge>
                    {n.attempts > 1 && <span className="text-muted-foreground"> after {n.attempts} tries</span>}
                    {n.last_error && n.state !== 'sent' && <div className={sub}>{sentence(n.last_error)}</div>}
                  </TableCell>
                  <TableCell className={stacked.cell} data-label="When" title={fullTime(n.created_at)}>{relativeTime(n.created_at)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>
      )}
    </>
  )
}
