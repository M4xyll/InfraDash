import { Layers } from 'lucide-react'
import { memo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { Asset } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { IPAddress } from '@/components/data/IPAddress'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TagList } from '@/components/data/TagList'
import { cn } from '@/lib/cn'
import { statusTone, TONE_CLASSES } from '@/lib/status'

import { secondaryHostname } from '../../lib/format'
import { AgentState } from '../shared/AgentState'
import { LiveTraffic } from '../shared/LiveTraffic'
import { LiveUsage } from '../shared/LiveUsage'
import { Specs } from '../shared/Specs'

import { PlacementCell } from './PlacementCell'

/**
 * Asset card. The whole card is clickable through the name link's
 * stretched hit area; inner controls (copy, tags, links) sit above it.
 */
export const AssetCard = memo(function AssetCard({
  asset,
  onTagClick,
}: {
  asset: Asset
  onTagClick?: (tag: string) => void
}) {
  const { t } = useTranslation('inventory')
  const tone = statusTone('asset', asset.status)
  const host = secondaryHostname(asset)
  const isServer = asset.kind === 'server'
  return (
    <article
      className={cn(
        'group relative flex min-w-0 flex-col overflow-hidden panel transition-[border-color,box-shadow] duration-150',
        'focus-within:border-line-strong hover:border-line-strong hover:shadow-md',
        asset.status === 'down' && 'border-down/30',
      )}
    >
      {/* Status accent: a full-height edge for servers, a short tick for guests. */}
      <span
        aria-hidden
        className={cn(
          'absolute left-0 rounded-r-full',
          isServer ? 'inset-y-0 w-[3px]' : 'top-3 bottom-3 w-0.5',
          TONE_CLASSES[tone].solid,
        )}
      />
      <header className="flex items-start gap-3 px-4 pt-4">
        <AssetIcon kind={asset.kind} subtype={asset.subtype} variant="tile" size="md" />
        <div className="min-w-0 flex-1">
          <h3 className="truncate text-md font-semibold text-fg">
            <Link
              to={`/assets/${asset.id}`}
              className="rounded-xs outline-offset-2 after:absolute after:inset-0 after:content-[''] focus-visible:outline-2"
            >
              {asset.name}
            </Link>
          </h3>
          <p className={cn('truncate text-2xs text-fg-subtle', host && 'font-mono')}>
            {host ?? t(`common:assetKind.${asset.kind}`)}
          </p>
        </div>
        <StatusBadge status={asset.status} />
      </header>
      <div className="flex flex-col gap-3 px-4 pt-3 pb-4">
        <div className="flex min-w-0 items-center justify-between gap-3 text-sm">
          <span className="relative z-raised min-w-0">
            <IPAddress value={asset.primary_ip} />
          </span>
          <span className="relative z-raised min-w-0">
            <PlacementCell asset={asset} />
          </span>
        </div>
        <Specs asset={asset} />
        <div className="flex items-end justify-between gap-4">
          <LiveUsage asset={asset} className="flex-1" />
          <LiveTraffic asset={asset} />
        </div>
      </div>
      <footer className="mt-auto flex min-h-10 items-center justify-between gap-3 border-t border-line-subtle bg-surface-2/40 px-4 py-2">
        <div className="flex min-w-0 items-center gap-3 text-xs">
          {asset.kind !== 'container' ? <AgentState asset={asset} className="text-xs" /> : null}
          {asset.children_count > 0 ? (
            <span className="inline-flex items-center gap-1 text-fg-subtle">
              <Layers className="size-3.5" aria-hidden />
              {t('card.children', { count: asset.children_count })}
            </span>
          ) : null}
        </div>
        <TagList
          tags={asset.tags}
          max={2}
          onTagClick={onTagClick}
          className="relative z-raised justify-end"
        />
      </footer>
    </article>
  )
})
