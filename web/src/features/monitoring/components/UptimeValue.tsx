import { cn } from '@/lib/cn'
import { EMPTY_VALUE, formatPercent } from '@/lib/format'
import { TONE_CLASSES } from '@/lib/status'

import { uptimeTone } from '../lib/format'

/** Uptime percentage with two decimals, tinted only when below target. */
export function UptimeValue({
  value,
  className,
}: {
  value: number | null | undefined
  className?: string
}) {
  const text = formatPercent(value, { decimals: 2 })
  const tone = uptimeTone(value)
  return (
    <span
      className={cn(
        'numeric whitespace-nowrap',
        text === EMPTY_VALUE
          ? 'text-fg-faint'
          : tone === 'neutral'
            ? 'text-fg'
            : TONE_CLASSES[tone].text,
        className,
      )}
    >
      {text}
    </span>
  )
}
