import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { Spinner } from '@/components/ui/Spinner'

import type { InstallPhase } from './InstallUpdateDialog'

/** Body of the install dialog: phase line, live sidecar log, errors. */
export function InstallBody({
  phase,
  jobLog,
  error,
}: {
  phase: InstallPhase
  jobLog: string[] | undefined
  error: string | null
}) {
  const { t } = useTranslation('updates')
  const logRef = useRef<HTMLPreElement>(null)

  const lines = jobLog ?? []
  useEffect(() => {
    const el = logRef.current
    if (el) el.scrollTop = el.scrollHeight
  }, [lines.length])

  const running = phase === 'running' || phase === 'verifying'
  return (
    <div className="flex flex-col gap-4">
      {running && (
        <p className="flex items-center gap-2 text-sm text-fg-subtle">
          <Spinner className="size-3.5" />
          {phase === 'verifying' ? t('install.verifying') : t('install.running')}
        </p>
      )}
      {phase === 'success' && <p className="text-sm font-medium text-up">{t('install.success')}</p>}
      {error && <p className="rounded-md bg-down-soft px-3 py-2 text-sm text-down">{error}</p>}
      {lines.length > 0 && (
        <pre
          ref={logRef}
          className="max-h-56 overflow-y-auto rounded-md bg-surface-2 p-3 font-mono text-xs leading-5 text-fg-muted"
        >
          {lines.join('\n')}
        </pre>
      )}
      {phase === 'confirm' && (
        <p className="text-xs text-fg-faint">
          {t('install.confirmHint', {
            defaultValue:
              'The server pulls the image, restarts and everyone is briefly disconnected. Agents keep reporting.',
          })}
        </p>
      )}
    </div>
  )
}
