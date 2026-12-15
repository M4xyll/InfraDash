import { Link } from 'react-router'

import type { Asset } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { cn } from '@/lib/cn'

import { secondaryHostname } from '../../lib/format'

/** Kind icon, name (a real link) and hostname of an asset row. */
export function AssetNameCell({
  asset,
  className,
}: {
  asset: Pick<Asset, 'id' | 'kind' | 'subtype' | 'name' | 'hostname'>
  className?: string
}) {
  const host = secondaryHostname(asset)
  return (
    <div className={cn('flex min-w-0 items-center gap-2.5', className)}>
      <AssetIcon kind={asset.kind} subtype={asset.subtype} variant="tile" size="sm" />
      <div className="min-w-0">
        <Link
          to={`/assets/${asset.id}`}
          onClick={(e) => e.stopPropagation()}
          className="block max-w-[18rem] truncate rounded-xs font-medium text-fg underline-offset-2 hover:text-accent-ink hover:underline"
        >
          {asset.name}
        </Link>
        {host ? (
          <p className="max-w-[18rem] truncate font-mono text-2xs text-fg-subtle">{host}</p>
        ) : null}
      </div>
    </div>
  )
}
