/**
 * IPv4 address space of the whole inventory, counted like the dashboard and
 * the TV view (GET /overview `ipam`): over top-level subnets only (nested ones
 * are inside their parent already) and against the *usable* size, so that
 * used + free = usable. `/ipam/summary` reports the same `free`, but its
 * `size` is the raw prefix size (network and broadcast included), which must
 * not be shown as the total next to a usable free count.
 */
import type { Subnet } from '@/api/types'

import { parseCidr } from './cidr'
import { freeCount } from './usage'

export interface V4Capacity {
  /** Host addresses of the top-level IPv4 subnets. */
  usable: bigint
  /** Usable addresses without a record (and not the gateway). */
  free: bigint
  /** usable − free: recorded addresses in the usable range, plus unrecorded gateways. */
  used: bigint
}

type CapacitySubnet = Pick<Subnet, 'cidr' | 'version' | 'parent_subnet_id' | 'usage'>

/** Sums the usable and free IPv4 addresses of the top-level subnets. */
export function v4Capacity(subnets: readonly CapacitySubnet[]): V4Capacity {
  let usable = 0n
  let free = 0n
  for (const subnet of subnets) {
    if (subnet.version !== 4 || subnet.parent_subnet_id !== null) continue
    const info = parseCidr(subnet.cidr)
    if (!info || info.version !== 4) continue
    // Range-aware, like the IPAM page: the addresses outside the owned
    // ranges are not ours — neither usable nor used.
    const notOurs = subnet.usage.not_ours ? BigInt(subnet.usage.not_ours) : 0n
    const subnetUsable = info.usable > notOurs ? info.usable - notOurs : 0n
    const subnetFree = freeCount(subnet.usage)
    usable += subnetUsable
    free += subnetFree < subnetUsable ? subnetFree : subnetUsable
  }
  return { usable, free, used: usable - free }
}
