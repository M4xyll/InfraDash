import { useTranslation } from 'react-i18next'

import { Tooltip } from '@/components/ui/Tooltip'
import { cn } from '@/lib/cn'
import { realtime } from '@/lib/realtime/client'
import { useRealtimeStatus } from '@/lib/realtime/useRealtimeStatus'

/**
 * Live / reconnecting / offline indicator of the realtime connection.
 * Clicking it while reconnecting skips the backoff wait.
 */
export function ConnectionIndicator({ className }: { className?: string }) {
  const { t } = useTranslation()
  const state = useRealtimeStatus()
  const live = state === 'open'
  const connecting = state === 'connecting' || state === 'reconnecting'
  const label = t(`layout:realtime.${state}`)
  return (
    <Tooltip content={t(`layout:realtime.hint.${state}`)}>
      <button
        type="button"
        onClick={() => realtime.reconnectNow()}
        aria-label={label}
        className={cn(
          'inline-flex h-7 items-center gap-1.5 rounded-full border px-2.5 text-xs font-medium select-none',
          live && 'border-up/25 bg-up-soft text-up',
          connecting && 'border-degraded/25 bg-degraded-soft text-degraded',
          !live && !connecting && 'border-line bg-surface-2 text-fg-subtle',
          className,
        )}
      >
        <span className="relative flex size-1.5" aria-hidden>
          {live ? (
            <span className="absolute inset-0 animate-ping rounded-full bg-up-solid opacity-50 [animation-duration:2.4s] motion-reduce:hidden" />
          ) : null}
          <span
            className={cn(
              'relative size-1.5 rounded-full',
              live
                ? 'bg-up-solid'
                : connecting
                  ? 'animate-blink bg-degraded-solid'
                  : 'bg-unknown-solid',
            )}
          />
        </span>
        <span className="hidden sm:inline">{label}</span>
      </button>
    </Tooltip>
  )
}
