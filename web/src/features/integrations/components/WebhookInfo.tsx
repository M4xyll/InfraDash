import { Webhook } from 'lucide-react'
import { useMemo } from 'react'
import { Trans, useTranslation } from 'react-i18next'

import { CodeBlock } from '@/components/ui/CodeBlock'
import { CopyButton } from '@/components/ui/CopyButton'

import { buildWebhookSnippet } from '../lib/webhookSnippet'

export interface WebhookInfoProps {
  /** Inbound URL, null until the integration exists. */
  url: string | null
}

const code = <code className="rounded-xs bg-surface-3 px-1 font-mono text-[0.7rem] text-fg-muted" />

/** Inbound webhook URL and how to sign deliveries (HMAC over timestamp + "." + body). */
export function WebhookInfo({ url }: WebhookInfoProps) {
  const { t } = useTranslation('integrations')
  const snippet = useMemo(
    () =>
      url ? buildWebhookSnippet({ url, secretPlaceholder: t('webhook.secretPlaceholder') }) : '',
    [url, t],
  )
  return (
    <section
      aria-labelledby="webhook-info-title"
      className="flex flex-col gap-3 rounded-lg border border-line-subtle bg-surface-2/40 p-4"
    >
      <h3 id="webhook-info-title" className="flex items-center gap-2 text-sm font-semibold text-fg">
        <Webhook className="size-4 text-fg-subtle" aria-hidden />
        {t('webhook.title')}
      </h3>
      {url ? (
        <>
          <div className="flex items-center gap-1 rounded-md border border-accent-line bg-accent-soft p-1 pl-3">
            <code className="min-w-0 flex-1 font-mono text-[0.78rem] break-all text-fg select-all">
              {url}
            </code>
            <CopyButton value={url} variant="primary" size="sm">
              {t('webhook.copyUrl')}
            </CopyButton>
          </div>
          <p className="text-xs text-fg-subtle">
            <Trans
              t={t}
              i18nKey="webhook.signing"
              components={{ code }}
              values={{
                signature: 'X-InfraDash-Signature',
                timestamp: 'X-InfraDash-Timestamp',
              }}
            />
          </p>
          <CodeBlock code={snippet} caption={t('webhook.snippetCaption')} wrap={false} />
        </>
      ) : (
        <p className="text-sm text-fg-subtle">{t('webhook.afterCreate')}</p>
      )}
    </section>
  )
}
