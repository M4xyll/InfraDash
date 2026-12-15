import { useViewportSync } from '../../hooks/useViewportSync'
import type { TopologyStore } from '../../state/topologyStore'
import { NodeDetailsPanel } from '../panel/NodeDetailsPanel'
import { BusyIndicator } from './BusyIndicator'
import { TopologyCanvas } from './TopologyCanvas'
import { ZoomControls } from './ZoomControls'

export interface CanvasAreaProps {
  store: TopologyStore
  snapToGrid: boolean
  onSnapChange: (value: boolean) => void
  minimap: boolean
  onMinimapChange: (value: boolean) => void
  onDragStart: () => void
  onFocusNode: (id: string) => void
}

/** The mounted canvas with its overlays; frames the graph whenever it (re)appears. */
export function CanvasArea({
  store,
  snapToGrid,
  onSnapChange,
  minimap,
  onMinimapChange,
  onDragStart,
  onFocusNode,
}: CanvasAreaProps) {
  useViewportSync(store)
  return (
    <>
      <TopologyCanvas
        snapToGrid={snapToGrid}
        showMinimap={minimap}
        onDragStart={onDragStart}
        onFocusNode={onFocusNode}
      >
        <ZoomControls
          snapToGrid={snapToGrid}
          onSnapChange={onSnapChange}
          minimap={minimap}
          onMinimapChange={onMinimapChange}
        />
        <BusyIndicator />
      </TopologyCanvas>
      <NodeDetailsPanel onFocus={onFocusNode} />
    </>
  )
}
