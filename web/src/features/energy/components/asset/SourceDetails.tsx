import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { EnergySource, IpmiConfig, ManualConfig, RedfishConfig } from '@/api/types'
import { KeyValueGrid, type KeyValueItem } from '@/components/data/KeyValueGrid'
import { TimeAgo } from '@/components/data/TimeAgo'
import { formatDuration } from '@/lib/format'

import { EnergyStatusBadge } from '../EnergyStatusBadge'
import { Power } from '../Quantity'
import { SourceTypeLabel } from '../SourceTypeLabel'

/** Type-specific settings of a source (never any secret: only whether it is set). */
function configItems(source: EnergySource, t: TFunction<'energy'>): KeyValueItem[] {
  const passwordSet = source.secret_fields_set.includes('password')
  const password = passwordSet ? t('secret.set') : t('secret.notSet')
  switch (source.type) {
    case 'redfish': {
      const c = source.config as RedfishConfig
      return [
        { label: t('sourceForm.url'), value: c.url, mono: true, wide: true },
        { label: t('sourceForm.username'), value: c.username, mono: true },
        { label: t('sourceForm.password'), value: password },
        {
          label: t('sourceCard.tls'),
          value: c.tls_fingerprint_sha256
            ? t('sourceCard.tlsPinned')
            : c.verify_tls
              ? t('sourceCard.tlsVerified')
              : t('sourceCard.tlsUnverified'),
        },
        { label: t('sourceForm.chassisId'), value: c.chassis_id || t('sourceCard.firstChassis') },
      ]
    }
    case 'ipmi': {
      const c = source.config as IpmiConfig
      return [
        { label: t('sourceForm.host'), value: `${c.host}:${c.port}`, mono: true },
        { label: t('sourceForm.username'), value: c.username, mono: true },
        { label: t('sourceForm.password'), value: password },
        {
          label: t('sourceForm.cipherSuite'),
          value: t(`sourceForm.cipherSuites.${c.cipher_suite}`),
        },
        {
          label: t('sourceForm.privilege'),
          value: t(`sourceForm.privileges.${c.privilege}.label`),
        },
      ]
    }
    case 'manual': {
      const c = source.config as ManualConfig
      return [{ label: t('sourceForm.watts'), value: <Power watts={c.watts} /> }]
    }
    case 'pdu':
      return [
        {
          label: t('sourceCard.outlets', { count: source.outlets.length }),
          wide: true,
          value: (
            <ul className="flex flex-col gap-0.5">
              {source.outlets.map((o) => (
                <li key={`${o.pdu.id}-${o.outlet}`}>
                  <Link
                    to="/energy/pdus"
                    className="underline-offset-2 hover:text-accent-ink hover:underline"
                  >
                    {o.pdu.name}
                  </Link>
                  <span className="numeric text-fg-subtle">
                    {' '}
                    · {t('sourceCard.outlet', { outlet: o.outlet })}
                  </span>
                </li>
              ))}
            </ul>
          ),
        },
      ]
  }
}

/** State and settings of a server's power source. */
export function SourceDetails({ source }: { source: EnergySource }) {
  const { t } = useTranslation('energy')
  const items: KeyValueItem[] = [
    { label: t('sourceCard.type'), value: <SourceTypeLabel type={source.type} /> },
    {
      label: t('sourceCard.status'),
      value: <EnergyStatusBadge status={source.status} lastError={source.last_error} />,
    },
    {
      label: t('sourceCard.lastReading'),
      value:
        source.last_reading_at !== null ? (
          <span className="flex flex-wrap items-baseline gap-x-2">
            <Power watts={source.last_watts} className="font-medium" />
            <TimeAgo date={source.last_reading_at} className="text-xs text-fg-subtle" />
          </span>
        ) : (
          <span className="text-fg-faint">{t('sourceCard.noReading')}</span>
        ),
    },
    {
      label: t('sourceCard.polling'),
      value: source.enabled
        ? t('sourceCard.every', { interval: formatDuration(source.poll_interval_seconds) })
        : t('sourceCard.paused'),
    },
    ...configItems(source, t),
  ]
  return <KeyValueGrid items={items} />
}
