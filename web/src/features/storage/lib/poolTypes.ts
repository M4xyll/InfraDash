import {
  Archive,
  Boxes,
  Cable,
  Database,
  FolderTree,
  HardDrive,
  Layers,
  Network,
  Server,
  Share2,
  ShieldCheck,
  type LucideIcon,
} from 'lucide-react'

import type { PoolType, Source } from '@/api/types'

/** Every pool type, in form order (local kinds first, then shared/network). */
export const POOL_TYPES: readonly PoolType[] = [
  'local',
  'dir',
  'lvm',
  'lvm-thin',
  'zfs',
  'btrfs',
  'ceph',
  'nfs',
  'cifs',
  'iscsi',
  'san',
  'nas',
  'pbs',
  'other',
]

/** Icon per pool type (labels come from storage:types.<type>). */
export const POOL_TYPE_ICONS: Record<PoolType, LucideIcon> = {
  local: HardDrive,
  dir: FolderTree,
  lvm: Layers,
  'lvm-thin': Layers,
  zfs: Database,
  btrfs: Database,
  ceph: Boxes,
  nfs: Share2,
  cifs: Share2,
  iscsi: Cable,
  san: Network,
  nas: Server,
  pbs: ShieldCheck,
  other: Archive,
}

export const SOURCES: readonly Source[] = ['manual', 'agent', 'proxmox']

/** Pools discovered by an agent or Proxmox: only location and notes are editable. */
export function isDiscovered(pool: { source: Source }): boolean {
  return pool.source !== 'manual'
}
