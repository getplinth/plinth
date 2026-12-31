import { useEffect, useState, type ReactNode } from 'react'
import type { RequestRecord } from './types'
import { Alert, AlertDescription, AlertTitle } from '@/ui/alert'
import { Badge } from '@/ui/badge'
import { Button } from '@/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/ui/card'
import { Checkbox } from '@/ui/checkbox'
import { Label } from '@/ui/label'
import { sentence } from './lib/format'
import { buildSections, progress, statusLabel } from './lib/steps'

/** A page's title block, the line under it, and a row of labelled facts. */
export const pageHead = 'mb-5 flex flex-wrap items-end justify-between gap-4'
export const pageSub = 'mt-1.5 mb-0 text-muted-foreground'
export const facts = 'mt-2 mb-0 flex flex-wrap gap-x-[22px] gap-y-1.5 text-[0.92rem] text-muted-foreground [&_b]:font-semibold [&_b]:text-foreground'

/** The logo: three courses of stone. */
export function Mark({ size = 26, className = '' }: { size?: number; className?: string }) {
  return (
    <svg className={`mark ${className}`} width={size} height={size} viewBox="0 0 26 26" aria-hidden="true">
      <rect x="5" y="3" width="17" height="6" rx="1.5" />
      <rect x="2" y="10" width="20" height="6" rx="1.5" opacity="0.72" />
      <rect x="4" y="17" width="20" height="6" rx="1.5" opacity="0.46" />
    </svg>
  )
}

/**
 * Progress as five courses laid from the bottom: filled slabs are finished
 * work, a paler one is in progress, a red one is where it stopped.
 */
export function StackGlyph({ rec }: { rec: RequestRecord }) {
  const p = progress(rec)
  const total = Math.max(p.total, 1)
  let filled = rec.status === 'succeeded' ? 5 : Math.floor((p.done / total) * 5)
  if (rec.status !== 'succeeded' && p.done > 0 && filled === 0) filled = 1
  const slabs = [0, 1, 2, 3, 4].map((i) => {
    if (i < filled) return 'on'
    if (i === filled && rec.status === 'failed') return 'fail'
    if (i === filled && (rec.status === 'running' || p.running > 0)) return 'run'
    return ''
  })
  return (
    <svg className="glyph mark" width="22" height="22" viewBox="0 0 22 22" aria-hidden="true">
      {slabs.map((cls, i) => (
        <rect key={i} className={cls} x={i % 2 ? 2 : 0} y={18 - i * 4.4} width="19" height="3.4" rx="1" />
      ))}
    </svg>
  )
}

const amber = 'border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-400'
const green = 'border-green-600/40 bg-green-600/10 text-green-700 dark:text-green-400'
const pillLook: Record<string, { variant: 'secondary' | 'destructive' | 'outline'; className?: string }> = {
  succeeded: { variant: 'outline', className: green },
  running: { variant: 'secondary' },
  failed: { variant: 'destructive' },
  rejected: { variant: 'destructive' },
  abandoned: { variant: 'destructive' },
  awaiting_approval: { variant: 'outline', className: amber },
}

export function StatusPill({ status }: { status: string }) {
  return <Badge {...(pillLook[status] ?? { variant: 'outline' })}>{statusLabel[status] ?? status}</Badge>
}

export function Banner({ kind = 'error', title, children }: { kind?: 'error' | 'info' | 'warn'; title?: string; children?: ReactNode }) {
  const tone = { error: 'border-destructive/40 bg-destructive/5', info: 'bg-muted', warn: 'border-amber-500/40 bg-amber-500/10' }[kind]
  return (
    <Alert variant={kind === 'error' ? 'destructive' : 'default'} role={kind === 'error' ? 'alert' : 'status'} className={`mb-4 ${tone}`}>
      {title && <AlertTitle>{title}</AlertTitle>}
      {children && <AlertDescription className="text-foreground">{children}</AlertDescription>}
    </Alert>
  )
}

/** A server error with the list of problems it reported. */
export function ErrorBanner({ message, details }: { message?: string; details?: string[] }) {
  if (!message) return null
  return (
    <Banner title={details && details.length ? `${sentence(message)}. Fix these and try again:` : sentence(message)}>
      {details && details.length > 0 && (
        <ul className="list-disc pl-5">
          {details.map((d) => (
            <li key={d}>{d}</li>
          ))}
        </ul>
      )}
    </Banner>
  )
}

export function Field({
  id,
  label,
  hint,
  error,
  optional,
  children,
}: {
  id: string
  label: string
  hint?: string
  error?: string
  optional?: boolean
  children: ReactNode
}) {
  return (
    <div className="mb-3.5 grid content-start gap-1.5">
      <Label htmlFor={id} className="block leading-snug">
        {label} {optional && <span className="font-normal text-muted-foreground">(optional)</span>}
      </Label>
      {children}
      {hint && !error && (
        <p className="m-0 text-sm text-muted-foreground" id={`${id}-hint`}>
          {hint}
        </p>
      )}
      {error && (
        <p className="m-0 text-sm font-medium text-destructive" id={`${id}-err`}>
          {error}
        </p>
      )}
    </div>
  )
}

/** Describe an input for assistive technology: its hint or error and validity. */
export function describe(id: string, error?: string, hint?: string) {
  return {
    'aria-invalid': error ? true : undefined,
    'aria-describedby': error ? `${id}-err` : hint ? `${id}-hint` : undefined,
  } as const
}

/** A destructive button that needs a second click to confirm. */
export function ConfirmButton({ label, confirmLabel, onConfirm, disabled }: { label: string; confirmLabel: string; onConfirm: () => void; disabled?: boolean }) {
  const [armed, setArmed] = useState(false)
  useEffect(() => {
    if (!armed) return
    const t = setTimeout(() => setArmed(false), 4000)
    return () => clearTimeout(t)
  }, [armed])
  return (
    <Button
      type="button"
      size="sm"
      variant="destructive"
      className={armed ? 'bg-destructive text-white hover:bg-destructive/90' : undefined}
      disabled={disabled}
      onClick={() => {
        if (armed) {
          setArmed(false)
          onConfirm()
        } else setArmed(true)
      }}
    >
      {armed ? confirmLabel : label}
    </Button>
  )
}

/** Every step of a request as stacked courses, grouped by application and project. */
export function Courses({ rec }: { rec: RequestRecord }) {
  const sections = buildSections(rec)
  return (
    <div aria-live="polite">
      {sections.map((s) => (
        <section className="team" key={s.title} aria-label={s.project ? `Project ${s.title}` : 'Application'}>
          <div className="team-head">
            <h2>{s.title}</h2>
            {s.project && <span className="font-mono text-[0.86em] text-muted-foreground">{rec.application}-{s.project}</span>}
          </div>
          <ol className="courses">
            {s.steps.map((st) => (
              <li className="course" data-status={st.status} key={st.key}>
                <div className="what">
                  <strong>{st.label}</strong>
                  {st.env && <Badge variant="outline" className="font-mono lowercase">{st.env}</Badge>}
                  {st.attempts > 1 && <span className="text-muted-foreground">tried {st.attempts} times</span>}
                </div>
                <div className="state">{statusLabel[st.status]}</div>
                {st.error && (
                  <p className="why">
                    {st.error} <span className="text-muted-foreground">(step <code>{st.key}</code>)</span>
                  </p>
                )}
              </li>
            ))}
          </ol>
        </section>
      ))}
    </div>
  )
}

/** A checkbox with a title and, optionally, a line that explains it. */
export function CheckRow({ id, checked, onChange, title, children }: { id: string; checked: boolean; onChange: (checked: boolean) => void; title: string; children?: ReactNode }) {
  return (
    <div className="mb-3.5 flex items-start gap-2.5">
      <Checkbox id={id} checked={checked} onCheckedChange={(v) => onChange(v === true)} />
      <Label htmlFor={id} className="flex-col items-start gap-1 leading-snug">
        {title}
        {children && <span className="font-normal text-muted-foreground">{children}</span>}
      </Label>
    </div>
  )
}

/** What a page shows when there is nothing to list. */
export function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <Card className="mb-4 items-center text-center">
      <CardHeader className="w-full">
        <CardTitle role="heading" aria-level={2}>{title}</CardTitle>
      </CardHeader>
      {children && <CardContent className="grid justify-items-center gap-3 text-muted-foreground">{children}</CardContent>}
    </Card>
  )
}
