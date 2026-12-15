import { Link } from 'react-router'

import type { AssetRef } from '@/api/types'
import { cn } from '@/lib/cn'

import { AssetIcon } from './AssetIcon'
import { StatusDot } from './StatusDot'

export interface AssetLinkProps {
  asset: Pick<AssetRef, 'id' | 'kind' | 'name'> & { status?: AssetRef['status']; subtype?: string }
  /** Show the kind icon (default true). */
  icon?: boolean
  /** Show the status dot (default true when status is known). */
  status?: boolean
  className?: string
}

/** Link to /assets/:id with kind icon and status mark. */
export function AssetLink({ asset, icon = true, status = true, className }: AssetLinkProps) {
  return (
    <Link
      to={`/assets/${asset.id}`}
      onClick={(e) => e.stopPropagation()}
      className={cn(
        'group inline-flex max-w-full min-w-0 items-center gap-1.5 rounded-xs text-fg transition-colors hover:text-accent-ink',
        className,
      )}
    >
      {icon ? (
        <AssetIcon
          kind={asset.kind}
          subtype={asset.subtype}
          size="sm"
          className="text-fg-subtle group-hover:text-accent-ink"
        />
      ) : null}
      <span className="truncate font-medium underline-offset-2 group-hover:underline">
        {asset.name}
      </span>
      {status && asset.status ? <StatusDot status={asset.status} size="sm" /> : null}
    </Link>
  )
}
