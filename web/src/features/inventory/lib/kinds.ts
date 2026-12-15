import type { AssetKind, LocationKind, Source } from '@/api/types'

/** Every asset kind, in hierarchy order. */
export const ASSET_KINDS: readonly AssetKind[] = ['server', 'vm', 'container']

/** Subtypes offered per kind (internal/server/db/migrations/00002_inventory.sql). */
export const KIND_SUBTYPES: Record<AssetKind, readonly string[]> = {
  server: ['dedicated', 'baremetal', 'nas', 'backup', 'other'],
  vm: ['vps', 'vds', 'vm', 'lxc'],
  container: ['docker', 'podman', 'other'],
}

/** Kinds allowed as parent (docs/api.md §3: server ⇒ none, vm ⇒ server, container ⇒ server|vm). */
export const PARENT_KINDS: Record<AssetKind, readonly AssetKind[]> = {
  server: [],
  vm: ['server'],
  container: ['server', 'vm'],
}

/** Kinds a given kind can host as direct children. */
export const CHILD_KINDS: Record<AssetKind, readonly AssetKind[]> = {
  server: ['vm', 'container'],
  vm: ['container'],
  container: [],
}

/** Hypervisors a server can run (schema comment on assets.hypervisor). */
export const HYPERVISORS = ['proxmox', 'esxi', 'hyperv', 'kvm', 'xen', 'other'] as const

/** Sources of an asset record. */
export const SOURCES: readonly Source[] = ['manual', 'agent', 'proxmox']

/** Location kinds, in display order. */
export const LOCATION_KINDS: readonly LocationKind[] = [
  'datacenter',
  'colocation',
  'cloud',
  'office',
  'homelab',
  'other',
]

/** Common ISO 4217 currencies offered for the monthly cost. */
export const CURRENCIES = [
  'EUR',
  'USD',
  'GBP',
  'CHF',
  'CAD',
  'AUD',
  'JPY',
  'PLN',
  'SEK',
  'NOK',
  'DKK',
  'CZK',
] as const

/** List page of each kind. */
export const KIND_LIST_PATH: Record<AssetKind, string> = {
  server: '/servers',
  vm: '/vms',
  container: '/containers',
}

/** i18n section (namespace inventory) of each kind's list page. */
export type KindSection = 'servers' | 'vms' | 'containers'

export const KIND_SECTION: Record<AssetKind, KindSection> = {
  server: 'servers',
  vm: 'vms',
  container: 'containers',
}

/** Agents can be installed on servers and VMs (enrollment tokens accept these kinds). */
export function canHaveAgent(kind: AssetKind): kind is 'server' | 'vm' {
  return kind === 'server' || kind === 'vm'
}
