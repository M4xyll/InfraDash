import { Calculator, Info } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { formatAddress, MIN_PREFIX, parseCidr } from '../lib/cidr'
import { BigCount } from './BigCount'
import { VersionBadge } from './VersionBadge'

export interface CidrPreviewProps {
  /** Raw text of the CIDR input. */
  value: string
  className?: string
}

/**
 * Live calculation of the typed network (client-side, BigInt for IPv6):
 * network, broadcast, usable range and size, so mistakes show before saving.
 */
export function CidrPreview({ value, className }: CidrPreviewProps) {
  const { t } = useTranslation('ipam')
  const info = value.trim() ? parseCidr(value) : null

  return (
    <section
      aria-live="polite"
      aria-label={t('preview.title')}
      className={cn('rounded-lg border border-line bg-surface-inset px-3.5 py-3', className)}
    >
      <header className="flex items-center justify-between gap-2">
        <h3 className="flex items-center gap-1.5 text-xs font-medium text-fg-subtle">
          <Calculator aria-hidden className="size-3.5" />
          {t('preview.title')}
        </h3>
        {info ? (
          <span className="flex items-center gap-2 text-2xs text-fg-subtle">
            <span className="numeric">
              {t('preview.prefix', { prefix: info.prefix, bits: info.hostBits })}
            </span>
            <VersionBadge version={info.version} />
          </span>
        ) : null}
      </header>

      {!info ? (
        <p className="mt-2 text-xs text-fg-subtle">
          {value.trim() ? t('preview.invalid') : t('preview.empty')}
        </p>
      ) : (
        <>
          {!info.isNetworkAddress ? (
            <p className="mt-2 flex items-start gap-1.5 text-xs text-degraded">
              <Info aria-hidden className="mt-0.5 size-3.5 shrink-0" />
              <span>
                {t('preview.normalized')}{' '}
                <code className="font-mono text-fg">{info.normalized}</code>
              </span>
            </p>
          ) : null}
          {info.prefix < MIN_PREFIX[info.version] ? (
            <p className="mt-2 text-xs text-down">
              {t(info.version === 4 ? 'form.errors.prefixV4' : 'form.errors.prefixV6')}
            </p>
          ) : null}
          <dl className="mt-2.5 grid grid-cols-1 gap-x-4 gap-y-2 sm:grid-cols-2">
            <Row label={t('preview.network')}>{formatAddress(info.network, info.version)}</Row>
            <Row label={t('preview.broadcast')}>
              {info.broadcast === null ? (
                <span className="font-sans text-fg-faint">{t('preview.none')}</span>
              ) : (
                formatAddress(info.broadcast, info.version)
              )}
            </Row>
            <Row label={t('preview.firstUsable')}>
              {formatAddress(info.firstUsable, info.version)}
            </Row>
            <Row label={t('preview.lastUsable')}>
              {formatAddress(info.lastUsable, info.version)}
            </Row>
            <Row label={t('preview.size')} plain>
              <BigCount value={info.size} />
            </Row>
            <Row label={t('preview.usable')} plain>
              <BigCount value={info.usable} />
            </Row>
          </dl>
        </>
      )}
    </section>
  )
}

function Row({ label, plain, children }: { label: string; plain?: boolean; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col">
      <dt className="text-2xs text-fg-subtle">{label}</dt>
      <dd
        className={cn(
          'truncate text-fg',
          plain ? 'text-sm font-medium' : 'font-mono text-[0.78rem]',
        )}
      >
        {children}
      </dd>
    </div>
  )
}
