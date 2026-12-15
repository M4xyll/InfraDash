import { Maximize, Minimize, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { TopologyInclude } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { IconButton } from '@/components/ui/IconButton'

import type { LayoutManager } from '../../hooks/useLayoutManager'
import type { NodeSearch as NodeSearchState } from '../../hooks/useNodeSearch'
import type { LayoutDirection } from '../../lib/types'
import { useTopologyStore } from '../../state/storeContext'
import type { TopologyState } from '../../state/topologyStore'
import { LayoutControls } from '../layouts/LayoutControls'
import { DirectionToggle } from './DirectionToggle'
import { FiltersMenu, type LocationOption } from './FiltersMenu'
import { LegendPopover } from './LegendPopover'
import { NodeSearch } from './NodeSearch'

const selectBusy = (s: TopologyState) => s.busy

export interface TopologyToolbarProps {
  manager: LayoutManager
  canWrite: boolean
  autosave: boolean
  onAutosaveChange: (value: boolean) => void
  search: NodeSearchState
  onFocusNode: (id: string) => void
  include: Record<TopologyInclude, boolean>
  onIncludeChange: (key: TopologyInclude, value: boolean) => void
  locations: readonly LocationOption[]
  locationId: string | null
  onLocationChange: (id: string | null) => void
  direction: LayoutDirection
  onDirectionChange: (direction: LayoutDirection) => void
  onArrange: () => void
  /** False while there is nothing to arrange (loading, empty). */
  canvasReady: boolean
  fullscreen: { supported: boolean; active: boolean; toggle: () => void }
}

/** Bar above the canvas: layouts and saving, search, filters and view tools. */
export function TopologyToolbar(props: TopologyToolbarProps) {
  const { t } = useTranslation('topology')
  const busy = useTopologyStore(selectBusy)
  const { fullscreen } = props

  return (
    <div className="relative z-raised flex flex-wrap items-center gap-2 border-b border-line-subtle bg-bg/85 px-3 py-2 backdrop-blur-md sm:px-4">
      <h1 className="sr-only mr-1 text-md font-display text-fg 2xl:not-sr-only">
        {t('topology.title')}
      </h1>
      <div className="flex min-w-0 items-center gap-2">
        <LayoutControls
          manager={props.manager}
          canWrite={props.canWrite}
          ready={props.canvasReady}
          autosave={props.autosave}
          onAutosaveChange={props.onAutosaveChange}
        />
      </div>
      <NodeSearch
        search={props.search}
        onFocus={props.onFocusNode}
        className="order-last w-full md:order-none md:w-64 lg:w-80"
      />
      <div className="ml-auto flex items-center gap-1.5">
        <FiltersMenu
          include={props.include}
          onIncludeChange={props.onIncludeChange}
          locations={props.locations}
          locationId={props.locationId}
          onLocationChange={props.onLocationChange}
        />
        <DirectionToggle value={props.direction} onChange={props.onDirectionChange} />
        <Button
          size="sm"
          icon={<Sparkles />}
          // An empty map still places its lone internet node: no spinner for that.
          loading={busy && props.canvasReady}
          disabled={!props.canvasReady}
          onClick={props.onArrange}
          aria-label={t('toolbar.arrange')}
        >
          <span className="max-lg:sr-only">{t('toolbar.arrange')}</span>
        </Button>
        <LegendPopover />
        {fullscreen.supported ? (
          <IconButton
            size="sm"
            label={fullscreen.active ? t('toolbar.exitFullscreen') : t('toolbar.fullscreen')}
            icon={fullscreen.active ? <Minimize /> : <Maximize />}
            onClick={fullscreen.toggle}
          />
        ) : null}
      </div>
    </div>
  )
}
