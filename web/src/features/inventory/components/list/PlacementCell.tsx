import { MapPin } from 'lucide-react'
import { Link } from 'react-router'

import type { Asset } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { EMPTY_VALUE } from '@/lib/format'

/** Location of a server, or host (parent) of a VM / container. */
export function PlacementCell({ asset }: { asset: Pick<Asset, 'kind' | 'parent' | 'location'> }) {
  if (asset.kind !== 'server' && asset.parent) {
    return <AssetLink asset={asset.parent} className="max-w-[14rem] text-sm" />
  }
  if (asset.location) {
    return (
      <Link
        to={`/servers?location_id=${asset.location.id}`}
        onClick={(e) => e.stopPropagation()}
        className="inline-flex max-w-[14rem] items-center gap-1.5 rounded-xs text-sm text-fg-muted hover:text-fg"
      >
        <MapPin className="size-3.5 shrink-0 text-fg-faint" aria-hidden />
        <span className="truncate">{asset.location.name}</span>
      </Link>
    )
  }
  return <span className="text-fg-faint">{EMPTY_VALUE}</span>
}
