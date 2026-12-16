import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { Subnet } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { IPAddress } from '@/components/data/IPAddress'
import { KeyValueGrid, type KeyValueItem } from '@/components/data/KeyValueGrid'
import { TagList } from '@/components/data/TagList'
import { TimeAgo } from '@/components/data/TimeAgo'
import { cn } from '@/lib/cn'

import { useSubnet } from '../api'
import { formatAddress, parseCidr } from '../lib/cidr'
import { SEGMENT_FILL_CLASSES } from '../lib/slotStyles'
import { freeCount, USAGE_SEGMENT_KEYS } from '../lib/usage'
import { BigCount } from './BigCount'
import { UsageDonut } from './UsageDonut'

/** Usage donut with its legend, and the subnet's properties. */
export function SubnetOverview({ subnet }: { subnet: Subnet }) {
  const { t } = useTranslation('ipam')
  const info = parseCidr(subnet.cidr)
  const parent = useSubnet(subnet.parent_subnet_id ?? undefined)
  const free = freeCount(subnet.usage)

  const items: KeyValueItem[] = [
    {
      label: t('detail.network'),
      value: info ? formatAddress(info.network, info.version) : subnet.cidr,
      mono: true,
    },
    {
      label: t('detail.broadcast'),
      value: info && info.broadcast !== null ? formatAddress(info.broadcast, info.version) : null,
      mono: true,
    },
    {
      label: t('detail.usableRange'),
      value: info
        ? `${formatAddress(info.firstUsable, info.version)} – ${formatAddress(info.lastUsable, info.version)}`
        : null,
      mono: true,
      wide: subnet.version === 6,
    },
    { label: t('detail.size'), value: <BigCount value={subnet.usage.size} /> },
    { label: t('detail.usable'), value: info ? <BigCount value={info.usable} /> : null },
    {
      label: t('detail.gateway'),
      value: subnet.gateway ? <IPAddress value={subnet.gateway} /> : null,
    },
    { label: t('detail.vlan'), value: subnet.vlan_id },
    {
      label: t('detail.dns'),
      value:
        subnet.dns_servers.length > 0 ? (
          <span className="flex flex-wrap gap-x-3 gap-y-1">
            {subnet.dns_servers.map((ip) => (
              <IPAddress key={ip} value={ip} />
            ))}
          </span>
        ) : null,
    },
    { label: t('detail.location'), value: subnet.location?.name },
    {
      label: t('detail.routedTo'),
      value: subnet.routed_to ? <AssetLink asset={subnet.routed_to} /> : null,
    },
    {
      label: t('detail.parent'),
      value: subnet.parent_subnet_id ? (
        <Link
          to={`/ipam/subnets/${subnet.parent_subnet_id}`}
          className="font-mono text-[0.8rem] text-fg underline-offset-2 hover:text-accent-ink hover:underline"
        >
          {parent.data?.cidr ?? t('detail.parentLink')}
        </Link>
      ) : null,
    },
    {
      label: t('detail.tags'),
      value: subnet.tags.length > 0 ? <TagList tags={subnet.tags} max={8} /> : null,
    },
    { label: t('detail.updated'), value: <TimeAgo date={subnet.updated_at} /> },
  ]
  if (subnet.description) {
    items.push({ label: t('detail.description'), value: subnet.description, wide: true })
  }

  return (
    <section className="grid gap-6 panel p-5 lg:grid-cols-[auto_minmax(0,1fr)]">
      <div className="flex items-center gap-6 lg:flex-col lg:items-start xl:flex-row xl:items-center">
        <UsageDonut usage={subnet.usage} usable={info?.usable} />
        <ul className="flex min-w-40 flex-col gap-1.5 text-sm" aria-label={t('detail.breakdown')}>
          {USAGE_SEGMENT_KEYS.map((key) => (
            <LegendRow
              key={key}
              swatch={SEGMENT_FILL_CLASSES[key]}
              label={t(`usage.${key}`)}
              value={<BigCount value={subnet.usage[key]} />}
              muted={subnet.usage[key] === 0}
            />
          ))}
          <LegendRow
            swatch="border border-line bg-surface-inset"
            label={t('usage.free')}
            value={<BigCount value={free} />}
          />
          {subnet.usage.not_ours ? (
            <LegendRow
              swatch="border border-dashed border-line bg-surface-inset"
              label={t('usage.notOurs')}
              value={<BigCount value={subnet.usage.not_ours} />}
            />
          ) : null}
        </ul>
      </div>
      <KeyValueGrid items={items} columns={3} className="content-start" />
    </section>
  )
}

function LegendRow({
  swatch,
  label,
  value,
  muted,
}: {
  swatch: string
  label: string
  value: ReactNode
  muted?: boolean
}) {
  return (
    <li className={cn('flex items-center justify-between gap-4', muted && 'text-fg-subtle')}>
      <span className="flex items-center gap-2">
        <span aria-hidden className={cn('size-2.5 rounded-[3px]', swatch)} />
        {label}
      </span>
      <span className="font-medium">{value}</span>
    </li>
  )
}
