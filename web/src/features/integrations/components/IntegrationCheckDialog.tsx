import { PlugZap, RefreshCw } from 'lucide-react'
import { useEffect, useEffectEvent, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Integration } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/Dialog'
import { ErrorState } from '@/components/ui/ErrorState'
import { Spinner } from '@/components/ui/Spinner'

import { useSyncIntegration, useTestIntegration } from '../api'

import { CheckResult } from './CheckResult'

export type CheckKind = 'test' | 'sync'

export interface IntegrationCheckDialogProps {
  /** Integration and action to run; null closes the dialog. */
  target: { integration: Integration; kind: CheckKind } | null
  onClose: () => void
}

/** Runs "Test connection" or "Sync now" from the list and shows the outcome. */
export function IntegrationCheckDialog({ target, onClose }: IntegrationCheckDialogProps) {
  const { t } = useTranslation('integrations')
  const test = useTestIntegration()
  const sync = useSyncIntegration()
  const mutation = target?.kind === 'sync' ? sync : test
  const run = () => {
    if (!target) return
    test.reset()
    sync.reset()
    mutation.mutate(target.integration.id)
  }
  const runOnOpen = useEffectEvent(run)
  const targetKey = target ? `${target.kind}:${target.integration.id}` : null
  useEffect(() => {
    if (targetKey) runOnOpen()
  }, [targetKey])

  // Keep the last target while the dialog animates out.
  const [shown, setShown] = useState(target)
  if (target && target !== shown) setShown(target)
  const kind = shown?.kind ?? 'test'
  return (
    <Dialog open={target !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        size="md"
        icon={kind === 'sync' ? <RefreshCw /> : <PlugZap />}
        title={kind === 'sync' ? t('check.syncTitle') : t('check.testTitle')}
        description={shown?.integration.name}
      >
        <div aria-live="polite" className="min-h-24">
          {mutation.isPending ? (
            <div className="flex flex-col items-center justify-center gap-3 py-8 text-sm text-fg-subtle">
              <Spinner size={20} label={null} />
              {kind === 'sync' ? t('check.syncRunning') : t('check.testRunning')}
            </div>
          ) : mutation.data ? (
            <CheckResult
              result={mutation.data}
              okTitle={kind === 'sync' ? t('check.syncOk') : t('check.testOk')}
              failTitle={kind === 'sync' ? t('check.syncFailed') : t('check.testFailed')}
            />
          ) : mutation.error ? (
            <ErrorState error={mutation.error} size="compact" />
          ) : null}
        </div>
        <DialogFooter className="-mx-5 mt-5 -mb-5">
          <Button variant="ghost" onClick={onClose}>
            {t('common:actions.close')}
          </Button>
          <Button
            icon={kind === 'sync' ? <RefreshCw /> : <PlugZap />}
            loading={mutation.isPending}
            onClick={run}
          >
            {t('check.runAgain')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
