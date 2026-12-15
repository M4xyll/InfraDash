import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { AssetDetail } from '@/api/types'

import { assetBreadcrumbs, type AssetCrumb } from '../lib/breadcrumbs'
import { KIND_SECTION } from '../lib/kinds'

/**
 * Breadcrumbs of an asset page ("Servers › pve › web"), shared by the page
 * header and the top bar so both always show the same path.
 */
export function useAssetBreadcrumbs(
  asset: Pick<AssetDetail, 'kind' | 'name' | 'ancestors'> | undefined,
): AssetCrumb[] | null {
  const { t } = useTranslation('inventory')
  return useMemo(
    () => (asset ? assetBreadcrumbs(asset, (k) => t(`${KIND_SECTION[k]}.title`)) : null),
    [asset, t],
  )
}
