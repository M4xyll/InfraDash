import type { EdgeTypes } from '@xyflow/react'

import { LinkEdge } from './LinkEdge'
import { UplinkEdge } from './UplinkEdge'

/** One component per topology edge type (module constant: React Flow needs a stable object). */
export const edgeTypes = {
  uplink: UplinkEdge,
  contains: LinkEdge,
  hosts: LinkEdge,
  backup: LinkEdge,
  storage: LinkEdge,
} satisfies EdgeTypes
