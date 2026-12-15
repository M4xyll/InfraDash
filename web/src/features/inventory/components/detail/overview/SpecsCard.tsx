import { Cpu } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { IPAddress } from '@/components/data/IPAddress'
import { KeyValueGrid, type KeyValueItem } from '@/components/data/KeyValueGrid'
import { Bitrate, Bytes } from '@/components/data/Units'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { formatDateTime } from '@/lib/format'

/** Hardware and system facts of the asset. */
export function SpecsCard({ asset }: { asset: Asset }) {
  const { t } = useTranslation('inventory')
  const items: (KeyValueItem | false)[] = [
    {
      label: t('specs.kind'),
      value: [
        t(`common:assetKind.${asset.kind}`),
        asset.subtype && t(`subtypes.${asset.subtype}`, { defaultValue: asset.subtype }),
      ]
        .filter(Boolean)
        .join(' · '),
    },
    {
      label: t('specs.hostname'),
      value: asset.hostname,
      mono: true,
      copy: asset.hostname || undefined,
    },
    {
      label: t('specs.primaryIp'),
      value: asset.primary_ip ? <IPAddress value={asset.primary_ip} /> : null,
    },
    { label: t('specs.os'), value: asset.os },
    { label: t('specs.cpu'), value: asset.cpu_model },
    {
      label: t('specs.coresLabel'),
      value: asset.cpu_cores === null ? null : t('specs.cores', { count: asset.cpu_cores }),
    },
    {
      label: t('specs.memory'),
      value: asset.memory_bytes === null ? null : <Bytes value={asset.memory_bytes} />,
    },
    {
      label: t('specs.disk'),
      value: asset.disk_bytes === null ? null : <Bytes value={asset.disk_bytes} />,
    },
    asset.kind !== 'container' && {
      label: t('specs.bandwidth'),
      value:
        asset.bandwidth_capacity_mbps === null ? null : (
          <Bitrate mbps={asset.bandwidth_capacity_mbps} />
        ),
    },
    { label: t('specs.provider'), value: asset.provider },
    asset.kind === 'server' && {
      label: t('specs.hypervisor'),
      value:
        asset.hypervisor &&
        t(`hypervisors.${asset.hypervisor}`, { defaultValue: asset.hypervisor }),
    },
    asset.kind === 'container' && {
      label: t('specs.image'),
      value: asset.image,
      mono: true,
      wide: true,
    },
    asset.external_ref !== null && {
      label: t('specs.externalRef'),
      value: asset.external_ref,
      mono: true,
      copy: asset.external_ref,
    },
    { label: t('specs.created'), value: formatDateTime(asset.created_at) },
    { label: t('specs.updated'), value: formatDateTime(asset.updated_at) },
  ]
  return (
    <Card>
      <CardHeader icon={<Cpu />} title={t('overview.specs')} />
      <CardBody>
        <KeyValueGrid items={items.filter((i): i is KeyValueItem => i !== false)} columns={3} />
      </CardBody>
    </Card>
  )
}
