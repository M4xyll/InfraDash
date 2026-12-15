import '@xyflow/react/dist/style.css'
import './topology.css'

import {
  Background,
  BackgroundVariant,
  MiniMap,
  ReactFlow,
  type AriaLabelConfig,
  type NodeMouseHandler,
} from '@xyflow/react'
import { useCallback, useMemo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { useLowDetail } from '../../hooks/useLowDetail'
import { GRID_SIZE } from '../../lib/constants'
import { STATUS_STYLES, toneOf } from '../../lib/statusStyles'
import type { TopoFlowEdge, TopoFlowNode } from '../../lib/types'
import { selectEdges, selectHasMatches, selectNodes } from '../../state/selectors'
import { useTopologyStore, useTopologyStoreApi } from '../../state/storeContext'
import { edgeTypes } from '../edges/edgeTypes'
import { nodeTypes } from '../nodes/nodeTypes'

export interface TopologyCanvasProps {
  snapToGrid: boolean
  showMinimap: boolean
  /** Called when a drag starts (ends a running arrange animation). */
  onDragStart: () => void
  /** Double-click: centre and zoom on the node. */
  onFocusNode: (id: string) => void
  children?: ReactNode
}

const SNAP_GRID: [number, number] = [GRID_SIZE, GRID_SIZE]
const PRO_OPTIONS = { hideAttribution: false }

function minimapColor(node: TopoFlowNode): string {
  if (node.type === 'internet') return 'var(--c-accent)'
  if (node.type === 'location') return 'var(--c-fg-faint)'
  return STATUS_STYLES[toneOf(node.data.status)].fill
}

/**
 * The React Flow canvas: memoised custom nodes/edges, viewport culling
 * (onlyRenderVisibleElements) and moves committed to the store when they
 * settle (drag end, arrow keys). Read-only users can still drag; nothing is
 * saved for them.
 */
export function TopologyCanvas({
  snapToGrid,
  showMinimap,
  onDragStart,
  onFocusNode,
  children,
}: TopologyCanvasProps) {
  const { t } = useTranslation('topology')
  const store = useTopologyStoreApi()
  const nodes = useTopologyStore(selectNodes)
  const edges = useTopologyStore(selectEdges)
  const searching = useTopologyStore(selectHasMatches)
  const lowDetail = useLowDetail()

  // Stable handlers: React Flow copies changed props into its store on every render.
  const onNodeDoubleClick = useCallback<NodeMouseHandler<TopoFlowNode>>(
    (_event, node) => onFocusNode(node.id),
    [onFocusNode],
  )

  const ariaLabelConfig = useMemo<Partial<AriaLabelConfig>>(
    () => ({
      'node.a11yDescription.default': t('canvas.a11y.node'),
      'node.a11yDescription.keyboardDisabled': t('canvas.a11y.node'),
      // React Flow passes the arrow key as an English word ("up", "left"...).
      'node.a11yDescription.ariaLiveMessage': ({ direction, x, y }) =>
        t('canvas.a11y.moved', {
          direction: t(`canvas.a11y.directions.${direction}`, { defaultValue: direction }),
          x: Math.round(x),
          y: Math.round(y),
        }),
      'edge.a11yDescription.default': t('canvas.a11y.edge'),
      'minimap.ariaLabel': t('canvas.minimap'),
    }),
    [t],
  )

  return (
    <ReactFlow<TopoFlowNode, TopoFlowEdge>
      className={cn('topo-canvas', searching && 'is-searching', lowDetail && 'is-low-detail')}
      aria-label={t('canvas.label')}
      nodes={nodes}
      edges={edges}
      nodeTypes={nodeTypes}
      edgeTypes={edgeTypes}
      onNodesChange={store.applyNodeChanges}
      onNodeDragStart={onDragStart}
      onSelectionDragStart={onDragStart}
      onNodeDoubleClick={onNodeDoubleClick}
      nodesConnectable={false}
      edgesFocusable={false}
      edgesReconnectable={false}
      // Raised edges would cut across location headers (uplinks run along
      // that row); the selection highlight is enough to follow them.
      elevateEdgesOnSelect={false}
      deleteKeyCode={null}
      snapToGrid={snapToGrid}
      snapGrid={SNAP_GRID}
      onlyRenderVisibleElements
      zoomOnDoubleClick={false}
      minZoom={0.05}
      maxZoom={2}
      ariaLabelConfig={ariaLabelConfig}
      proOptions={PRO_OPTIONS}
    >
      <Background
        variant={BackgroundVariant.Dots}
        gap={GRID_SIZE}
        size={1.2}
        color={snapToGrid ? 'var(--c-line-strong)' : 'var(--c-line)'}
      />
      {showMinimap ? (
        <MiniMap<TopoFlowNode>
          pannable
          zoomable
          nodeColor={minimapColor}
          nodeStrokeWidth={0}
          nodeBorderRadius={6}
          maskColor="var(--c-overlay)"
          bgColor="var(--c-surface-1)"
          className="max-sm:hidden!"
          style={{ width: 200, height: 136, marginBottom: 28 }}
        />
      ) : null}
      {children}
    </ReactFlow>
  )
}
