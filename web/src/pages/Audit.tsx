import { api } from '../api'
import { Banner, Empty } from '../components'
import { useLoad } from '../hooks'
import { fullTime, relativeTime } from '../lib/format'
import type { AuditEntry } from '../types'
import { Badge } from '@/ui/badge'
import { Card } from '@/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { stacked } from '../table-styles'

export function AuditPage() {
  const { data, error, loading } = useLoad((s) => api<AuditEntry[]>('/audit?limit=200', { signal: s }), [])
  return (
    <>
      <div className="page-head">
        <div>
          <h1>Audit log</h1>
          <p className="sub">Who changed what, newest first. Secrets are never recorded.</p>
        </div>
      </div>
      {error && <Banner title="Could not load the audit log.">{' '}{error}</Banner>}
      {loading && !data && <p className="muted" role="status">Loading…</p>}
      {data && data.length === 0 && <Empty title="Nothing recorded yet" />}
      {data && data.length > 0 && (
        <Card className={stacked.card}>
          <Table className={stacked.table}>
            <TableHeader className={stacked.header}>
              <TableRow className={stacked.row}><TableHead scope="col" className={stacked.head}>When</TableHead><TableHead scope="col" className={stacked.head}>Who</TableHead><TableHead scope="col" className={stacked.head}>Action</TableHead><TableHead scope="col" className={stacked.head}>Target</TableHead></TableRow>
            </TableHeader>
            <TableBody className={stacked.body}>
              {data.map((e) => (
                <TableRow key={e.id} className={stacked.row}>
                  <TableCell className={stacked.cell} data-label="When" title={fullTime(e.at)}>{relativeTime(e.at)}</TableCell>
                  <TableCell className={stacked.cell} data-label="Who">{e.actor}</TableCell>
                  <TableCell className={stacked.cell} data-label="Action"><Badge variant="outline">{e.action}</Badge></TableCell>
                  <TableCell className={`${stacked.cell} font-mono break-all`} data-label="Target">{e.target}
                    {e.detail != null && <pre className="mt-1.5 mb-0 max-w-md overflow-auto rounded-lg border bg-muted p-2.5 text-xs">{JSON.stringify(e.detail, null, 2)}</pre>}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>
      )}
    </>
  )
}
