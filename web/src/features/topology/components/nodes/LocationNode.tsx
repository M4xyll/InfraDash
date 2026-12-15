import type { NodeProps } from '@xyflow/react'
import { MapPin } from 'lucide-react'
import { memo } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import type { TopoFlowNode } from '../../lib/types'
import { CollapseToggle } from './CollapseToggle'
import { NodeA11yLabel } from './NodeA11yLabel'
import { NodeHandles } from './NodeHandles'

/** Header of a location group: the site the servers below belong to. */
export const LocationNode = memo(function LocationNode({
  id,
  data,
  selected,
  sourcePosition,
  targetPosition,
}: NodeProps<TopoFlowNode>) {
  const { t } = useTranslation('topology')
  const { topo } = data
  return (
    <div
      className={cn(
        'topo-node relative flex size-full items-center gap-3 overflow-hidden rounded-lg border bg-surface-2 pr-2 pl-3 shadow-sm',
        selected ? 'border-accent ring-2 ring-accent/30' : 'border-line hover:border-line-strong',
      )}
    >
      <NodeHandles source={sourcePosition} target={targetPosition} />
      <span aria-hidden className="absolute inset-x-0 top-0 h-0.5 bg-accent/60" />
      <span className="grid size-8 shrink-0 place-items-center rounded-md bg-accent-soft text-accent-ink">
        <MapPin aria-hidden className="size-4" />
      </span>
      <div className="min-w-0 flex-1 leading-tight">
        <div className="text-2xs font-medium tracking-wider text-fg-subtle uppercase">
          {t('nodeType.location')}
        </div>
        <div className="truncate text-sm font-display text-fg">{topo.label}</div>
        {topo.sublabel ? <span className="sr-only">{topo.sublabel}</span> : null}
        <NodeA11yLabel type="location" status={null} />
      </div>
      {data.childCount > 0 ? (
        <CollapseToggle
          nodeId={id}
          collapsed={data.collapsed}
          childCount={data.childCount}
          hiddenCount={data.hiddenCount}
        />
      ) : null}
    </div>
  )
})
