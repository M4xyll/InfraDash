import { useViewportStore } from '@xyflow/react'

import { LOW_DETAIL_ZOOM } from '../lib/constants'

const selectLowDetail = (s: { transform: [number, number, number] }) =>
  s.transform[2] < LOW_DETAIL_ZOOM

/**
 * True while zoomed out past LOW_DETAIL_ZOOM. Nodes then drop secondary
 * details; the boolean only flips at the threshold, so panning and zooming
 * do not re-render nodes.
 */
export function useLowDetail(): boolean {
  return useViewportStore(selectLowDetail)
}
