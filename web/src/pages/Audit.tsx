import { Link } from 'react-router-dom'
import { api } from '../api'
import { Banner, Empty, pageHead, pageSub } from '../components'
import { useLoad } from '../hooks'
import { actionLabel, describeTarget, detailLines } from '../lib/audit'
import { fullTime, relativeTime } from '../lib/format'
import type { AuditEntry } from '../types'
import { Card } from '@/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/ui/table'
import { stacked } from '../table-styles'

function Target({ entry }: { entry: AuditEntry }) {
  const t = describeTarget(entry)
  return (
    <div>
      {t.kind && <span className="text-muted-foreground">{t.kind} </span>}
      {t.to ? <Link className="underline" to={t.to}>{t.name}</Link> : t.name}
    </div>
  )
}

export function AuditPage() {
  const { data, error, loading } = useLoad((s) => api<AuditEntry[]>('/audit?limit=200', { signal: s }), [])
  return (
    <>
      <div className={pageHead}>
        <div>
          <h1>Audit log</h1>
          <p className={pageSub}>Who changed what, newest first. Secrets are never recorded.</p>
        </div>
      </div>
      {error && <Banner title="Could not load the audit log.">{' '}{error}</Banner>}
      {loading && !data && <p className="text-muted-foreground" role="status">Loading…</p>}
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
                  <TableCell className={stacked.cell} data-label="Action">{actionLabel(e.action)}</TableCell>
                  <TableCell className={`${stacked.cell} wrap-anywhere`} data-label="Target">
                    <Target entry={e} />
                    {detailLines(e.detail).map((line) => <div key={line} className="text-sm text-muted-foreground">{line}</div>)}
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
