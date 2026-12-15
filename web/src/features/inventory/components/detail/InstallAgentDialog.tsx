import { Bot, KeyRound, TriangleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { CodeBlock } from '@/components/ui/CodeBlock'
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/Dialog'
import { formatDateTime, formatRelative } from '@/lib/format'

import { useCreateEnrollmentToken } from '../../relatedApi'

/**
 * Generates a single-use enrollment token bound to this asset and shows the
 * install commands. The secret lives only in the mutation result: it is
 * dropped when the dialog closes, and the dialog cannot be dismissed by
 * accident while it is displayed.
 */
export function InstallAgentDialog({
  asset,
  open,
  onOpenChange,
}: {
  asset: Pick<Asset, 'id' | 'name'> & { kind: 'server' | 'vm' }
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation('inventory')
  const enroll = useCreateEnrollmentToken()
  const result = enroll.data
  const close = () => {
    onOpenChange(false)
    enroll.reset()
  }
  return (
    <Dialog open={open} onOpenChange={(next) => (next ? onOpenChange(true) : close())}>
      <DialogContent
        size="lg"
        icon={<Bot />}
        title={t('installAgent.title', { name: asset.name })}
        description={t('installAgent.description')}
        dismissible={!result}
      >
        {result ? (
          <div className="flex flex-col gap-4">
            <p className="flex items-start gap-2 rounded-md border border-degraded/30 bg-degraded-soft px-3 py-2 text-sm text-fg">
              <TriangleAlert className="mt-0.5 size-4 shrink-0 text-degraded" aria-hidden />
              <span>{t('installAgent.shownOnce')}</span>
            </p>
            <CodeBlock
              prompt
              code={result.install.command}
              caption={t('installAgent.standard')}
              copyLabel={t('installAgent.copyCommand')}
            />
            <CodeBlock
              prompt
              code={result.install.premium_command}
              caption={t('installAgent.premium')}
              copyLabel={t('installAgent.copyCommand')}
            />
            <p className="text-xs text-fg-subtle">{t('installAgent.tokenPrivacy')}</p>
            <p className="flex flex-wrap items-center gap-x-1.5 text-xs text-fg-subtle">
              <KeyRound className="size-3.5" aria-hidden />
              <span className="font-mono">{result.token.token_prefix}…</span>
              <span aria-hidden>·</span>
              <span>{t('installAgent.singleUse')}</span>
              <span aria-hidden>·</span>
              <time
                dateTime={result.token.expires_at}
                title={formatDateTime(result.token.expires_at)}
              >
                {t('installAgent.expires', { when: formatRelative(result.token.expires_at) })}
              </time>
            </p>
          </div>
        ) : (
          <ol className="flex list-decimal flex-col gap-1.5 pl-5 text-sm text-fg-muted">
            <li>{t('installAgent.step1')}</li>
            <li>{t('installAgent.step2')}</li>
            <li>{t('installAgent.step3')}</li>
          </ol>
        )}
        <DialogFooter className="-mx-5 mt-5 -mb-5">
          {result ? (
            <Button variant="primary" onClick={close}>
              {t('installAgent.done')}
            </Button>
          ) : (
            <>
              <Button variant="ghost" onClick={close} disabled={enroll.isPending}>
                {t('common:actions.cancel')}
              </Button>
              <Button
                variant="primary"
                icon={<KeyRound />}
                loading={enroll.isPending}
                onClick={() =>
                  enroll.mutate({
                    name: asset.name,
                    asset_id: asset.id,
                    asset_kind: asset.kind,
                    max_uses: 1,
                    expires_in_hours: 24,
                  })
                }
              >
                {t('installAgent.generate')}
              </Button>
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
