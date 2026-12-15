import { ExternalLink, MonitorPlay } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { CreateTokenResponse } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { CopyButton } from '@/components/ui/CopyButton'
import { SecretReveal } from '@/components/ui/SecretReveal'

import { kioskAddress } from '../../lib/tokens'
import { QrCode } from '../shared/QrCode'

/** One-time display of a new token: the secret, and for kiosk tokens the TV link and QR code. */
export function TokenCreatedView({ result }: { result: CreateTokenResponse }) {
  const { t } = useTranslation('admin')
  const tvUrl = result.kiosk_url ? kioskAddress(window.location.origin, result.kiosk_url) : null
  return (
    <div className="flex flex-col gap-5">
      <SecretReveal
        secret={result.secret}
        label={t('tokens.created.secret', { name: result.token.name })}
        warning={t('tokens.created.warning')}
      />
      {tvUrl ? (
        <section
          aria-labelledby="kiosk-link-title"
          className="flex flex-col gap-4 rounded-lg border border-line bg-surface-2/40 p-4 sm:flex-row sm:items-start"
        >
          <QrCode
            value={tvUrl}
            label={t('tokens.created.qrLabel')}
            className="mx-auto w-44 shrink-0 sm:mx-0 sm:w-40"
          />
          <div className="flex min-w-0 flex-1 flex-col gap-2">
            <h3
              id="kiosk-link-title"
              className="flex items-center gap-1.5 text-sm font-medium text-fg"
            >
              <MonitorPlay className="size-4 text-fg-subtle" aria-hidden />
              {t('tokens.created.tvTitle')}
            </h3>
            <p className="text-xs text-fg-subtle">{t('tokens.created.tvHint')}</p>
            <div className="flex items-center gap-1 rounded-md border border-line bg-surface-inset py-1 pr-1 pl-2.5">
              <code className="min-w-0 flex-1 truncate font-mono text-xs text-fg" title={tvUrl}>
                {tvUrl}
              </code>
              <CopyButton value={tvUrl} label={t('tokens.created.copyUrl')} />
            </div>
            <div>
              <Button asChild size="sm">
                <a href={tvUrl} target="_blank" rel="noreferrer noopener">
                  <ExternalLink aria-hidden />
                  {t('tokens.created.openTv')}
                </a>
              </Button>
            </div>
          </div>
        </section>
      ) : null}
    </div>
  )
}
