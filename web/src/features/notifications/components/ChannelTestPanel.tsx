import { Send } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { NotificationChannel } from '@/api/types'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Button } from '@/components/ui/Button'
import { CheckResult } from '@/features/integrations/components/CheckResult'
import { LastError } from '@/features/integrations/components/LastError'
import { describeError } from '@/lib/errorMessage'

import { useTestChannel } from '../api'

export interface ChannelTestPanelProps {
  channel: NotificationChannel
  canWrite: boolean
}

/** Delivery state of a channel (last send, last error) and "Send test" with its result. */
export function ChannelTestPanel({ channel, canWrite }: ChannelTestPanelProps) {
  const { t } = useTranslation('notifications')
  const test = useTestChannel()
  const result =
    test.data ?? (test.error ? { ok: false, message: describeError(test.error, t).title } : null)
  return (
    <section
      aria-labelledby="channel-test-title"
      className="flex flex-col gap-3 rounded-lg border border-line-subtle bg-surface-2/40 p-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0">
          <h3 id="channel-test-title" className="text-sm font-semibold text-fg">
            {t('test.title')}
          </h3>
          <p className="text-xs text-fg-subtle">
            {t('test.lastSent')}{' '}
            <TimeAgo
              date={channel.last_sent_at}
              fallback={t('table.never')}
              className="text-fg-muted"
            />
          </p>
        </div>
        {canWrite ? (
          <Button
            size="sm"
            icon={<Send />}
            loading={test.isPending}
            onClick={() => test.mutate(channel.id)}
          >
            {t('actions.sendTest')}
          </Button>
        ) : null}
      </div>
      {channel.last_error && !result ? <LastError error={channel.last_error} /> : null}
      {result ? (
        <CheckResult result={result} okTitle={t('test.ok')} failTitle={t('test.failed')} />
      ) : null}
      {canWrite ? <p className="text-xs text-fg-faint">{t('test.description')}</p> : null}
    </section>
  )
}
