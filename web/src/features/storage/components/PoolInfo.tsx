import { useTranslation } from 'react-i18next'

import type { StoragePool } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { KeyValueGrid, type KeyValueItem } from '@/components/data/KeyValueGrid'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'

import { PoolTypeBadge } from './PoolTypeBadge'

/** Properties of a pool. */
export function PoolInfo({ pool, className }: { pool: StoragePool; className?: string }) {
  const { t } = useTranslation('storage')
  const items: KeyValueItem[] = [
    { label: t('pool.type'), value: <PoolTypeBadge type={pool.type} /> },
    {
      label: t('pool.host'),
      value: pool.asset ? <AssetLink asset={pool.asset} /> : t('pools.standalone'),
    },
    { label: t('pool.location'), value: pool.location?.name },
    { label: t('pool.shared'), value: pool.shared ? t('pool.yes') : t('pool.no') },
    { label: t('pool.enabled'), value: pool.enabled ? t('pool.yes') : t('pool.no') },
    { label: t('pool.source'), value: t(`source.${pool.source}`) },
    {
      label: t('pool.content'),
      value: pool.content.length > 0 ? pool.content.join(', ') : null,
      mono: true,
    },
    { label: t('pool.updated'), value: <TimeAgo date={pool.updated_at} /> },
  ]
  if (pool.external_ref) {
    items.push({ label: t('pool.externalRef'), value: pool.external_ref, mono: true, wide: true })
  }
  if (pool.notes) items.push({ label: t('pool.notes'), value: pool.notes, wide: true })
  return (
    <Card className={className}>
      <CardHeader title={t('pool.details')} />
      <CardBody>
        <KeyValueGrid items={items} columns={2} />
      </CardBody>
    </Card>
  )
}
