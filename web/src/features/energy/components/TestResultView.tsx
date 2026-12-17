import { CircleCheck, CircleX, Hourglass } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { hasCode } from '@/api/errors'
import type { EnergyTestResult } from '@/api/types'
import { cn } from '@/lib/cn'
import { describeError } from '@/lib/errorMessage'

import { Power } from './Quantity'

/**
 * Outcome of a test reading: the watts read, the device's error (a failed
 * reading is a 200 with `ok: false`), or why the request itself failed —
 * tests share a budget of 10 per minute and answer 429 beyond it.
 */
export function TestResultView({
  result,
  error,
  className,
}: {
  result: EnergyTestResult | undefined
  error: unknown
  className?: string
}) {
  const { t } = useTranslation('energy')
  if (!result && !error) return null

  if (error) {
    const limited = hasCode(error, 'rate_limited')
    const described = describeError(error, t)
    return (
      <div
        role="status"
        className={cn(
          'flex items-start gap-2.5 rounded-lg border border-line bg-surface-2 p-3 text-sm',
          className,
        )}
      >
        <Hourglass className="mt-0.5 size-4 shrink-0 text-fg-subtle" aria-hidden />
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="font-semibold text-fg">
            {limited ? t('test.rateLimited') : described.title}
          </span>
          <span className="text-fg-muted">
            {limited ? t('test.rateLimitedHint') : described.description}
          </span>
        </div>
      </div>
    )
  }

  const ok = result?.ok === true
  const Icon = ok ? CircleCheck : CircleX
  return (
    <div
      role="status"
      className={cn(
        'flex items-start gap-2.5 rounded-lg border p-3 text-sm',
        ok ? 'border-up/30 bg-up-soft' : 'border-down/30 bg-down-soft',
        className,
      )}
    >
      <Icon className={cn('mt-0.5 size-4 shrink-0', ok ? 'text-up' : 'text-down')} aria-hidden />
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="font-semibold text-fg">
          {ok ? t('test.ok') : t('test.failed')}
          {ok && result?.watts !== null && result?.watts !== undefined ? (
            <>
              {' · '}
              <Power watts={result.watts} />
            </>
          ) : null}
        </span>
        {result?.message ? (
          <span className="break-words whitespace-pre-line text-fg-muted">{result.message}</span>
        ) : null}
      </div>
    </div>
  )
}
