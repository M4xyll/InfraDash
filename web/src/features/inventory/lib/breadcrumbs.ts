import type { AssetDetail, AssetKind } from '@/api/types'

import { KIND_LIST_PATH } from './kinds'

/** A text crumb (fits both PageHeader and the top bar); no `to` = current page. */
export interface AssetCrumb {
  label: string
  to?: string
}

/**
 * Breadcrumbs of an asset: the list of its root's kind (a VM under a server
 * starts at "Servers"), every ancestor, then the asset itself.
 */
export function assetBreadcrumbs(
  asset: Pick<AssetDetail, 'kind' | 'name' | 'ancestors'>,
  listLabel: (kind: AssetKind) => string,
): AssetCrumb[] {
  const rootKind = asset.ancestors[0]?.kind ?? asset.kind
  return [
    { label: listLabel(rootKind), to: KIND_LIST_PATH[rootKind] },
    ...asset.ancestors.map((a) => ({ label: a.name, to: `/assets/${a.id}` })),
    { label: asset.name },
  ]
}
