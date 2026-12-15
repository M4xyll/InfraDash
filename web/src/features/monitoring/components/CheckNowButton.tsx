import { Play } from 'lucide-react'
import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/Button'
import { IconButton } from '@/components/ui/IconButton'
import { cn } from '@/lib/cn'

import { useCheckMonitor } from '../api'
import { CheckResultPill } from './CheckResultPill'

/**
 * How long the result stays visible: briefly in table rows, where it floats
 * over neighbouring cells, longer next to the page-header button.
 */
const RESULT_VISIBLE_MS = { icon: 8_000, button: 20_000 } as const

export interface CheckNowButtonProps {
  monitorId: string
  monitorName: string
  /** icon: table rows; button: page headers. */
  variant?: 'icon' | 'button'
  className?: string
}

/**
 * Runs the check immediately and shows its result next to the button
 * (latency or error), announced to screen readers.
 */
export function CheckNowButton({
  monitorId,
  monitorName,
  variant = 'button',
  className,
}: CheckNowButtonProps) {
  const { t } = useTranslation('monitoring')
  const check = useCheckMonitor(monitorId)
  const timer = useRef<number | null>(null)

  useEffect(
    () => () => {
      if (timer.current !== null) window.clearTimeout(timer.current)
    },
    [],
  )

  const run = () => {
    if (timer.current !== null) window.clearTimeout(timer.current)
    check.mutate(undefined, {
      onSettled: () => {
        timer.current = window.setTimeout(() => check.reset(), RESULT_VISIBLE_MS[variant])
      },
    })
  }

  const label = t('check.runFor', { name: monitorName })
  return (
    <span
      className={cn('relative inline-flex items-center gap-2', className)}
      onClick={(e) => e.stopPropagation()}
      onKeyDown={(e) => e.stopPropagation()}
      role="presentation"
    >
      {/* In a table row the result floats left of the button instead of widening
          the column, which would shift every column of the table. */}
      <span
        aria-live="polite"
        className={cn(
          'inline-flex',
          variant === 'icon' &&
            'absolute top-1/2 right-full z-raised mr-1 -translate-y-1/2 rounded-md bg-surface-1 p-1 shadow-md ring-1 ring-line-subtle',
        )}
      >
        {check.isSuccess || check.isError ? (
          <CheckResultPill result={check.data} error={check.error} />
        ) : null}
      </span>
      {variant === 'icon' ? (
        <IconButton
          label={label}
          icon={<Play />}
          size="sm"
          loading={check.isPending}
          onClick={run}
        />
      ) : (
        // The visible text is the name (label in name, WCAG 2.5.3); the
        // detail page header already names the monitor.
        <Button icon={<Play />} loading={check.isPending} onClick={run}>
          {t('check.run')}
        </Button>
      )}
    </span>
  )
}
