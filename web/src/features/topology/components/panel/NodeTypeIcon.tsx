import { Archive, Database, Globe, MapPin } from 'lucide-react'
import { createElement } from 'react'

import type { AssetStatus, TopoNode } from '@/api/types'
import { assetIconFor } from '@/components/data/assetIcons'

import { StatusTile } from '../nodes/StatusTile'

/** Icon of any topology node, in a status-ringed tile. */
export function NodeTypeIcon({ node, status }: { node: TopoNode; status: AssetStatus | null }) {
  return <StatusTile status={status}>{iconOf(node)}</StatusTile>
}

function iconOf(node: TopoNode) {
  switch (node.type) {
    case 'internet':
      return <Globe />
    case 'location':
      return <MapPin />
    case 'backup_target':
      return <Archive />
    case 'storage_pool':
      return <Database />
    case 'server':
    case 'vm':
    case 'container':
      // createElement: the icon component is looked up, not created, per render.
      return createElement(assetIconFor(node.type, node.data.subtype))
  }
}
