import type { Asset, LiveMetrics } from '@/api/types'
import { useLiveMetrics } from '@/lib/realtime'

import { pickLive } from '../lib/format'

/**
 * Latest live sample of an asset: the realtime feed when it is newer than
 * the sample embedded in the API response. Re-renders only when this
 * asset's sample changes.
 */
export function useAssetLive(asset: Pick<Asset, 'id' | 'live'>): LiveMetrics | null {
  const fromFeed = useLiveMetrics(asset.id)
  return pickLive(fromFeed, asset.live)
}
