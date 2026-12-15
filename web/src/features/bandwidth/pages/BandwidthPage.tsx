import { Settings2 } from 'lucide-react'
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'

import { usePublicSettings } from '@/api/hooks/usePublicSettings'
import type { TimeRange } from '@/api/types'
import { Can } from '@/components/auth/Can'
import { Button } from '@/components/ui/Button'
import { PageHeader } from '@/components/ui/PageHeader'
import { PERMISSIONS } from '@/lib/permissions'
import { parseTimeRange } from '@/lib/timeRange'

import { useBandwidthSummary } from '../api'
import { AssetHistorySheet } from '../components/AssetHistorySheet'
import { AssetsTable } from '../components/AssetsTable'
import { HistorySection } from '../components/HistorySection'
import { LiveHero } from '../components/LiveHero'
import type { AssetRateRow } from '../lib/rates'

/** Default of alerts.bandwidth_warn_pct until public settings load. */
const DEFAULT_WARN_PCT = 80

/** /bandwidth: live totals, history with p95, and traffic per server and VM. */
export function BandwidthPage() {
  const { t } = useTranslation('bandwidth')
  const summary = useBandwidthSummary()
  const settings = usePublicSettings()
  const warnAt = settings.data?.['alerts.bandwidth_warn_pct'] ?? DEFAULT_WARN_PCT

  const [searchParams, setSearchParams] = useSearchParams()
  const range = parseTimeRange(searchParams.get('range'), '24h')
  const assetId = searchParams.get('asset')
  const setParam = useCallback(
    (key: string, value: string | null, replace = false) =>
      setSearchParams(
        (prev) => {
          const p = new URLSearchParams(prev)
          if (value) p.set(key, value)
          else p.delete(key)
          return p
        },
        { replace },
      ),
    [setSearchParams],
  )
  const setRange = (next: TimeRange) => setParam('range', next === '24h' ? null : next, true)

  // Kept after closing so the sheet does not empty itself while sliding out.
  const [lastRow, setLastRow] = useState<AssetRateRow | null>(null)
  const found = summary.data?.assets.find((a) => a.asset.id === assetId)
  const row = found ? { ...found, live: false } : lastRow
  if (found && found.asset.id !== lastRow?.asset.id) setLastRow({ ...found, live: false })

  return (
    <>
      <PageHeader
        title={t('bandwidth.title')}
        description={t('bandwidth.description')}
        actions={
          <Can perm={PERMISSIONS.settingsWrite}>
            <Button asChild>
              <Link to="/settings">
                <Settings2 aria-hidden />
                {t('bandwidth.capacitySettings')}
              </Link>
            </Button>
          </Can>
        }
      />
      <div className="flex flex-col gap-8">
        <LiveHero summary={summary.data} summaryLoading={summary.isPending} warnAt={warnAt} />
        <HistorySection
          range={range}
          onRangeChange={setRange}
          capacityMbps={summary.data?.total.capacity_mbps}
        />
        <AssetsTable
          summary={summary.data}
          loading={summary.isFetching}
          error={summary.error}
          onRetry={() => void summary.refetch()}
          warnAt={warnAt}
          selectedId={assetId}
          onSelect={(r) => setParam('asset', r.asset.id)}
        />
      </div>
      <AssetHistorySheet
        row={row}
        open={Boolean(found)}
        onOpenChange={(open) => {
          if (!open) setParam('asset', null)
        }}
        range={range}
        onRangeChange={setRange}
      />
    </>
  )
}
