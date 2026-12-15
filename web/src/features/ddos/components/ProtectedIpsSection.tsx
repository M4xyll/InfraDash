import { ShieldCheck } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { DDoSSummary, ProtectedIP } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { FilterChips } from '@/components/data/FilterChips'
import { IPAddress } from '@/components/data/IPAddress'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Badge } from '@/components/ui/Badge'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { Select } from '@/components/ui/Select'
import { Toolbar } from '@/components/ui/Toolbar'
import { EMPTY_VALUE } from '@/lib/format'

import { useProtectedIps } from '../api'
import { MitigationBadge } from './MitigationBadge'

const PAGE = 50
const ALL = 'all'

/**
 * IPs covered by the providers. Its paging lives in component state: the
 * URL's limit/offset already belong to the events table above.
 */
export function ProtectedIpsSection({ providers }: { providers: DDoSSummary['providers'] }) {
  const { t } = useTranslation('ddos')
  const [offset, setOffset] = useState(0)
  const [underAttack, setUnderAttack] = useState(false)
  const [integrationId, setIntegrationId] = useState<string | null>(null)
  const ips = useProtectedIps({
    under_attack: underAttack ? true : undefined,
    integration_id: integrationId ?? undefined,
    limit: PAGE,
    offset,
  })

  const columns = useMemo<DataTableColumn<ProtectedIP>[]>(
    () => [
      {
        id: 'ip',
        header: t('ips.ip'),
        width: '100%',
        cell: (r) => (
          <div className="flex min-w-24 flex-col items-start gap-1 [contain:inline-size]">
            <IPAddress value={r.ip} />
            {/* Phones have no state column. */}
            {r.under_attack ? (
              <Badge tone="down" variant="solid" dot className="sm:hidden">
                {t('ips.underAttack')}
              </Badge>
            ) : null}
          </div>
        ),
      },
      {
        id: 'attack',
        header: t('ips.state'),
        hideBelow: 'sm',
        cell: (r) =>
          r.under_attack ? (
            <Badge tone="down" variant="solid" dot>
              {t('ips.underAttack')}
            </Badge>
          ) : (
            <span className="text-xs text-fg-subtle">{t('ips.calm')}</span>
          ),
      },
      {
        id: 'mitigation',
        header: t('ips.mitigation'),
        cell: (r) => <MitigationBadge mode={r.mitigation} />,
      },
      {
        id: 'asset',
        header: t('events.asset'),
        cell: (r) =>
          r.asset ? (
            <AssetLink asset={r.asset} />
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
        hideBelow: 'md',
      },
      {
        id: 'provider',
        header: t('events.provider'),
        cell: (r) => (
          <span
            className="block max-w-40 truncate whitespace-nowrap text-fg-muted"
            title={r.integration.name}
          >
            {r.integration.name}
          </span>
        ),
        hideBelow: 'lg',
      },
      {
        id: 'updated',
        header: t('ips.updated'),
        align: 'right',
        cell: (r) => <TimeAgo date={r.updated_at} className="text-fg-muted" />,
        hideBelow: 'sm',
      },
    ],
    [t],
  )

  return (
    <section aria-labelledby="ddos-ips">
      <SectionHeader
        title={<span id="ddos-ips">{t('ips.title')}</span>}
        description={t('ips.description')}
      />
      <Toolbar aria-label={t('filters.label')}>
        <FilterChips<'attack'>
          label={t('ips.filter')}
          allLabel={t('ips.all')}
          value={underAttack ? 'attack' : null}
          onChange={(v) => {
            setUnderAttack(v === 'attack')
            setOffset(0)
          }}
          options={[{ value: 'attack', label: t('ips.onlyUnderAttack') }]}
        />
        {providers.length > 1 ? (
          <Select
            size="sm"
            aria-label={t('filters.provider')}
            value={integrationId ?? ALL}
            onValueChange={(v) => {
              setIntegrationId(v === ALL ? null : v)
              setOffset(0)
            }}
            options={[
              { value: ALL, label: t('filters.anyProvider') },
              ...providers.map((p) => ({ value: p.id, label: p.name })),
            ]}
            className="w-full sm:w-48"
          />
        ) : null}
      </Toolbar>
      <DataTable<ProtectedIP>
        caption={t('ips.title')}
        columns={columns}
        rows={ips.data?.items}
        getRowId={(r) => `${r.integration.id}:${r.ip}`}
        loading={ips.isFetching}
        error={ips.isError && !ips.data ? ips.error : undefined}
        onRetry={() => void ips.refetch()}
        density="compact"
        rowClassName={(r) => (r.under_attack ? 'bg-down-soft/50' : undefined)}
        pagination={{ total: ips.data?.total ?? 0, limit: PAGE, offset, onOffsetChange: setOffset }}
        empty={
          <EmptyState
            size="compact"
            icon={<ShieldCheck />}
            title={underAttack ? t('ips.noneUnderAttack') : t('ips.empty')}
            description={underAttack ? undefined : t('ips.emptyHint')}
          />
        }
      />
    </section>
  )
}
