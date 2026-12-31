import { useEffect, useState } from 'react'
import { api, messageOf } from './api'
import type { NameStatus } from './types'

const pause = 1000

/**
 * Says whether a project's names are free, a moment after typing stops.
 * `body` is the one-project request to check, or "" while the form is not ready.
 */
export function ProjectNameStatus({ body }: { body: string }) {
  // The answer is kept with what was asked, so an old one is never shown for new input.
  const [answer, setAnswer] = useState<{ body: string; status?: NameStatus }>({ body: '' })

  useEffect(() => {
    if (!body) return
    const abort = new AbortController()
    const timer = setTimeout(async () => {
      setAnswer({ body })
      try {
        const status = await api<NameStatus>('/requests/check', { method: 'POST', body: JSON.parse(body), signal: abort.signal })
        if (!abort.signal.aborted) setAnswer({ body, status })
      } catch (e) {
        if (!abort.signal.aborted) setAnswer({ body, status: { status: 'unknown', message: messageOf(e) } })
      }
    }, pause)
    return () => {
      clearTimeout(timer)
      abort.abort()
    }
  }, [body])

  const shown = body && answer.body === body ? answer : undefined
  const s = shown?.status
  return (
    <p role="status" className="-mt-2 mb-3.5 text-sm empty:hidden">
      {shown && !s && <span className="text-muted-foreground">Checking…</span>}
      {s?.status === 'available' && <span className="text-primary">Available</span>}
      {s?.status === 'taken' && <span className="text-destructive">Already taken: {s.message}</span>}
      {s?.status === 'unknown' && <span className="text-muted-foreground">Couldn’t check: {s.message}</span>}
    </p>
  )
}
