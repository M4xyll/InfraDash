import { Box, Container, Monitor, Server, ServerCog, type LucideIcon } from 'lucide-react'

import type { AssetKind } from '@/api/types'

const HYPERVISOR_SUBTYPES = new Set(['proxmox', 'hypervisor', 'esxi', 'xcp-ng', 'hyper-v', 'kvm'])

/** Icon component for an asset kind/subtype. */
export function assetIconFor(kind: AssetKind, subtype?: string): LucideIcon {
  const sub = subtype?.toLowerCase() ?? ''
  switch (kind) {
    case 'server':
      return HYPERVISOR_SUBTYPES.has(sub) ? ServerCog : Server
    case 'vm':
      return sub === 'lxc' ? Box : Monitor
    case 'container':
      return Container
  }
}
