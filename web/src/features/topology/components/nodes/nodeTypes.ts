import type { NodeTypes } from '@xyflow/react'

import { BackupTargetNode } from './BackupTargetNode'
import { ContainerNode } from './ContainerNode'
import { InternetNode } from './InternetNode'
import { LocationNode } from './LocationNode'
import { ServerNode } from './ServerNode'
import { StoragePoolNode } from './StoragePoolNode'
import { VmNode } from './VmNode'

/** One component per topology node type (module constant: React Flow needs a stable object). */
export const nodeTypes = {
  internet: InternetNode,
  location: LocationNode,
  server: ServerNode,
  vm: VmNode,
  container: ContainerNode,
  backup_target: BackupTargetNode,
  storage_pool: StoragePoolNode,
} satisfies NodeTypes
