import { Panel, useReactFlow, useViewportStore } from '@xyflow/react'
import { Grid3x3, Map as MapIcon, Minus, Plus, Scan } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { IconButton } from '@/components/ui/IconButton'
import { cn } from '@/lib/cn'
import { useMediaQuery } from '@/lib/hooks/useMediaQuery'
import { formatPercent } from '@/lib/format'

import { FIT_PADDING } from '../../hooks/useAutoLayout'

const selectZoom = (s: { transform: [number, number, number] }) => s.transform[2]

export interface ZoomControlsProps {
  snapToGrid: boolean
  onSnapChange: (value: boolean) => void
  minimap: boolean
  onMinimapChange: (value: boolean) => void
}

/** Zoom, fit, snap-to-grid and minimap toggles (bottom-left of the canvas). */
export function ZoomControls({
  snapToGrid,
  onSnapChange,
  minimap,
  onMinimapChange,
}: ZoomControlsProps) {
  const { t } = useTranslation('topology')
  const rf = useReactFlow()
  const zoom = useViewportStore(selectZoom)
  const reducedMotion = useMediaQuery('(prefers-reduced-motion: reduce)')
  const duration = reducedMotion ? 0 : 200

  return (
    <Panel position="bottom-left" className="m-3!">
      <div
        role="toolbar"
        aria-label={t('zoom.label')}
        className="flex items-center gap-0.5 rounded-lg border border-line bg-surface-1/90 p-1 shadow-md backdrop-blur-md"
      >
        <IconButton
          size="sm"
          label={t('zoom.out')}
          icon={<Minus />}
          tooltipSide="top"
          onClick={() => void rf.zoomOut({ duration })}
        />
        <button
          type="button"
          onClick={() => void rf.zoomTo(1, { duration })}
          aria-label={t('zoom.reset')}
          className="h-7 w-12 rounded-md numeric text-xs text-fg-muted transition-colors hover:bg-surface-2 hover:text-fg"
        >
          {formatPercent(zoom * 100, { decimals: 0 })}
        </button>
        <IconButton
          size="sm"
          label={t('zoom.in')}
          icon={<Plus />}
          tooltipSide="top"
          onClick={() => void rf.zoomIn({ duration })}
        />
        <span aria-hidden className="mx-0.5 h-4 w-px bg-line" />
        <IconButton
          size="sm"
          label={t('zoom.fit')}
          icon={<Scan />}
          tooltipSide="top"
          onClick={() => void rf.fitView({ padding: FIT_PADDING, duration: duration * 2 })}
        />
        <span aria-hidden className="mx-0.5 h-4 w-px bg-line" />
        <IconButton
          size="sm"
          label={t('zoom.snap')}
          icon={<Grid3x3 />}
          tooltipSide="top"
          aria-pressed={snapToGrid}
          onClick={() => onSnapChange(!snapToGrid)}
          className={cn(snapToGrid && 'bg-accent-soft text-accent-ink hover:bg-accent-soft')}
        />
        <IconButton
          size="sm"
          label={t('zoom.minimap')}
          icon={<MapIcon />}
          tooltipSide="top"
          aria-pressed={minimap}
          onClick={() => onMinimapChange(!minimap)}
          className={cn(
            'max-sm:hidden',
            minimap && 'bg-accent-soft text-accent-ink hover:bg-accent-soft',
          )}
        />
      </div>
    </Panel>
  )
}
