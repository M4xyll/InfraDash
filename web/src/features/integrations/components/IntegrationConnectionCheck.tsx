import { PlugZap, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Integration, IntegrationType } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { describeError } from '@/lib/errorMessage'

import { useSyncIntegration, useTestIntegration } from '../api'

import { CheckResult } from './CheckResult'

export interface IntegrationConnectionCheckProps {
  integration: Integration
  type: IntegrationType
  /** Unsaved edits: tests run against the saved configuration. */
  dirty: boolean
  canWrite: boolean
}

/** "Test connection" and "Sync now" with the server's verdict and details. */
export function IntegrationConnectionCheck({
  integration,
  type,
  dirty,
  canWrite,
}: IntegrationConnectionCheckProps) {
  const { t } = useTranslation('integrations')
  const test = useTestIntegration()
  const sync = useSyncIntegration()
  const last = latest(test, sync)
  const failure = test.error ?? sync.error
  return (
    <section
      aria-labelledby="integration-check-title"
      className="flex flex-col gap-3 rounded-lg border border-line-subtle bg-surface-2/40 p-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0">
          <h3 id="integration-check-title" className="text-sm font-semibold text-fg">
            {t('check.title')}
          </h3>
          <p className="text-xs text-fg-subtle">
            {dirty ? t('check.savedOnlyDirty') : t('check.savedOnly')}
          </p>
        </div>
        {canWrite ? (
          <div className="flex shrink-0 items-center gap-2">
            {type.supports_sync ? (
              <Button
                size="sm"
                icon={<RefreshCw />}
                loading={sync.isPending}
                disabled={test.isPending || !integration.enabled}
                onClick={() => {
                  test.reset()
                  sync.mutate(integration.id)
                }}
              >
                {t('actions.syncNow')}
              </Button>
            ) : null}
            <Button
              size="sm"
              icon={<PlugZap />}
              loading={test.isPending}
              disabled={sync.isPending}
              onClick={() => {
                sync.reset()
                test.mutate(integration.id)
              }}
            >
              {t('actions.test')}
            </Button>
          </div>
        ) : null}
      </div>
      {last ? (
        <CheckResult
          result={last.data}
          okTitle={last.kind === 'test' ? t('check.testOk') : t('check.syncOk')}
          failTitle={last.kind === 'test' ? t('check.testFailed') : t('check.syncFailed')}
        />
      ) : failure ? (
        <CheckResult
          result={{ ok: false, message: describeError(failure, t).title }}
          okTitle=""
          failTitle={test.error ? t('check.testFailed') : t('check.syncFailed')}
        />
      ) : null}
    </section>
  )
}

type Outcome = ReturnType<typeof useTestIntegration>

/** The result to show: only one mutation has data at a time (the other is reset). */
function latest(test: Outcome, sync: Outcome) {
  if (test.data) return { kind: 'test' as const, data: test.data }
  if (sync.data) return { kind: 'sync' as const, data: sync.data }
  return null
}
