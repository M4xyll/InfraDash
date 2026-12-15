import type { AssetDetail, TimeRange } from '@/api/types'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { AddressesCard } from '../network/AddressesCard'
import { BandwidthHistoryCard } from '../network/BandwidthHistoryCard'

/** IP addresses (ipam:read) and bandwidth history (metrics:read). */
export function NetworkTab({
  asset,
  range,
  onRangeChange,
}: {
  asset: AssetDetail
  range: TimeRange
  onRangeChange: (range: TimeRange) => void
}) {
  const canReadIpam = usePermission(PERMISSIONS.ipamRead)
  const canReadMetrics = usePermission(PERMISSIONS.metricsRead)
  return (
    <div className="flex flex-col gap-6">
      {canReadIpam ? <AddressesCard asset={asset} /> : null}
      {canReadMetrics ? (
        <BandwidthHistoryCard
          assetId={asset.id}
          capacityMbps={asset.bandwidth_capacity_mbps}
          range={range}
          onRangeChange={onRangeChange}
        />
      ) : null}
    </div>
  )
}
