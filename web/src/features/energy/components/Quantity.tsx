import type { UnitParts } from '@/lib/format'
import { EMPTY_VALUE } from '@/lib/format'
import { cn } from '@/lib/cn'

import { energyParts, powerParts } from '../lib/units'

function Parts({ parts, className }: { parts: UnitParts | null; className?: string }) {
  if (!parts) return <span className={cn('text-fg-faint', className)}>{EMPTY_VALUE}</span>
  return (
    <span className={cn('numeric whitespace-nowrap', className)}>
      {parts.value}
      <span className="ml-[0.25em] text-[0.82em] font-normal text-fg-subtle">{parts.unit}</span>
    </span>
  )
}

/** Power with a de-emphasised unit ("742 W", "1.24 kW"). */
export function Power({
  watts,
  className,
}: {
  watts: number | null | undefined
  className?: string
}) {
  return <Parts parts={powerParts(watts)} className={className} />
}

/** Energy with a de-emphasised unit ("5.27 kWh"). */
export function Energy({ kwh, className }: { kwh: number | null | undefined; className?: string }) {
  return <Parts parts={energyParts(kwh)} className={className} />
}
