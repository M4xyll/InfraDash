import type { TopologyState } from './topologyStore'

/**
 * Module-level selectors: stable function identities, so subscribing
 * components do not resubscribe on every render.
 */
export const selectNodes = (s: TopologyState) => s.nodes
export const selectEdges = (s: TopologyState) => s.edges
export const selectModel = (s: TopologyState) => s.model
export const selectDirection = (s: TopologyState) => s.direction
export const selectDirty = (s: TopologyState) => s.dirty
export const selectRevision = (s: TopologyState) => s.revision
export const selectMissingCount = (s: TopologyState) => s.missing.length
export const selectArrangeRequest = (s: TopologyState) => s.arrangeRequest
export const selectViewEpoch = (s: TopologyState) => s.viewEpoch
export const selectNodeCount = (s: TopologyState) => s.nodes.length
export const selectHasMatches = (s: TopologyState) => s.matches.size > 0
