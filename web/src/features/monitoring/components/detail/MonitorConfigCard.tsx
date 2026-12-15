import { Settings2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Monitor } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { KeyValueGrid, type KeyValueItem } from '@/components/data/KeyValueGrid'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { formatDateTime, formatDuration, formatNumber } from '@/lib/format'

import { MonitorTypeBadge } from '../MonitorTypeBadge'

/** Every setting of the monitor, read-only. */
export function MonitorConfigCard({ monitor }: { monitor: Monitor }) {
  const { t } = useTranslation('monitoring')
  const items: KeyValueItem[] = [
    { label: t('form.type'), value: <MonitorTypeBadge type={monitor.type} /> },
    { label: t('form.asset'), value: monitor.asset ? <AssetLink asset={monitor.asset} /> : null },
    {
      label: t('table.target'),
      value: monitor.target,
      mono: true,
      copy: monitor.target,
      wide: true,
    },
  ]
  if (monitor.type === 'tcp') items.push({ label: t('form.port'), value: monitor.port, mono: true })
  if (monitor.type === 'http') {
    items.push(
      { label: t('form.method'), value: monitor.http_method, mono: true },
      { label: t('form.expectedStatus'), value: monitor.expected_status, mono: true },
      { label: t('form.keyword'), value: monitor.http_keyword || null, mono: true },
      {
        label: t('form.verifyTls'),
        value: monitor.verify_tls ? t('detail.yes') : t('detail.no'),
      },
    )
  }
  items.push(
    { label: t('form.interval'), value: formatDuration(monitor.interval_seconds) },
    { label: t('form.timeout'), value: `${formatNumber(monitor.timeout_ms)} ms` },
    {
      label: t('form.threshold'),
      value: t('detail.thresholdValue', { count: monitor.failure_threshold }),
    },
    { label: t('detail.created'), value: formatDateTime(monitor.created_at) },
    { label: t('detail.updated'), value: formatDateTime(monitor.updated_at) },
  )
  return (
    <Card>
      <CardHeader icon={<Settings2 />} title={t('detail.configuration')} />
      <CardBody>
        <KeyValueGrid items={items} columns={2} />
      </CardBody>
    </Card>
  )
}
