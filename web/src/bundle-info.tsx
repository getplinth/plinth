import { Info } from 'lucide-react'
import { useState } from 'react'
import { Button } from './ui/button'
import { driverTitle } from './lib/drivers'
import type { BlueprintSummary } from './types'

/** An ⓘ button that lists what a service bundle creates. It opens on click or
 * tap, so it also works on phones and with the keyboard. */
export function BundleInfo({ bundle }: { bundle: BlueprintSummary }) {
  const [open, setOpen] = useState(false)
  const rows: [string, string][] = [['Source code', `${driverTitle(bundle.git_driver)} repository`]]
  if (bundle.registry_driver) rows.push(['Images', `${driverTitle(bundle.registry_driver)} registry`])
  if (bundle.database_types.length > 0) rows.push(['Database', `${bundle.database_types.map(driverTitle).join(' or ')} (optional)`])
  rows.push(['Kubernetes', `a namespace in ${bundle.environments.join(', ')}`])
  return (
    <div className="relative flex-none" onKeyDown={(e) => { if (e.key === 'Escape') setOpen(false) }} onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget)) setOpen(false) }}>
      <Button type="button" size="icon" variant="ghost" aria-label="What is in this service bundle" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Info aria-hidden="true" />
      </Button>
      {open && (
        <dl role="status" className="absolute top-full right-0 z-10 mt-1 grid w-max max-w-[min(20rem,85vw)] grid-cols-[max-content_1fr] gap-x-3 gap-y-1 rounded-lg border bg-popover p-3 text-sm text-popover-foreground shadow-md">
          {rows.map(([what, value]) => (
            <div key={what} className="contents">
              <dt className="text-muted-foreground">{what}</dt>
              <dd className="m-0">{value}</dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  )
}
