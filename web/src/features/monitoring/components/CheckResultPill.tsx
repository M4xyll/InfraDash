import { CircleCheck, CircleX, Hourglass } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { hasCode } from '@/api/errors'
import type { MonitorResult } from '@/api/types'
import { cn } from '@/lib/cn'
import { describeError } from '@/lib/errorMessage'

import { formatLatency } from '../lib/format'

/** Outcome of a "Check now": passing latency, failing check error, or request error. */
export function CheckResultPill({
  result,
  error,
}: {
  result: MonitorResult | undefined
  error: unknown
}) {
  const { t } = useTranslation('monitoring')
  let tone: 'up' | 'down' | 'neutral'
  let text: string
  let title: string | undefined
  if (error) {
    const limited = hasCode(error, 'rate_limited')
    tone = 'neutral'
    text = limited ? t('check.rateLimited') : describeError(error, t).title
  } else if (result?.ok) {
    tone = 'up'
    text = t('check.ok', { latency: formatLatency(result.latency_ms) })
  } else {
    tone = 'down'
    text = t('check.failed')
    title = result?.error || undefined
  }
  const Icon = tone === 'up' ? CircleCheck : tone === 'down' ? CircleX : Hourglass
  return (
    <span
      title={title}
      className={cn(
        'inline-flex h-6 max-w-56 animate-pop-in items-center gap-1 rounded-sm px-1.5 text-xs font-medium whitespace-nowrap motion-reduce:animate-none',
        tone === 'up' && 'bg-up-soft text-up',
        tone === 'down' && 'bg-down-soft text-down',
        tone === 'neutral' && 'bg-surface-2 text-fg-muted',
      )}
    >
      <Icon className="size-3.5 shrink-0" aria-hidden />
      <span className="truncate">
        {text}
        {title ? <span className="font-normal"> · {title}</span> : null}
      </span>
    </span>
  )
}
