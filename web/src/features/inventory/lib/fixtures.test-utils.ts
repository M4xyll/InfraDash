import type { Asset, TreeNode } from '@/api/types'

/** A complete Asset for tests; override what the test is about. */
export function makeAsset(overrides: Partial<Asset> = {}): Asset {
  return {
    id: '00000000-0000-4000-8000-000000000001',
    kind: 'server',
    subtype: 'dedicated',
    parent_id: null,
    location_id: null,
    name: 'pve-par-01',
    hostname: 'pve-par-01.example.net',
    description: '',
    tags: ['prod'],
    provider: 'OVHcloud',
    os: 'Debian 12',
    cpu_model: 'AMD EPYC 7443P',
    cpu_cores: 48,
    memory_bytes: 256 * 1024 ** 3,
    disk_bytes: 4 * 1024 ** 4,
    bandwidth_capacity_mbps: 1000,
    hypervisor: 'proxmox',
    image: '',
    source: 'manual',
    external_ref: null,
    discovered_state: '',
    status: 'up',
    status_reason: '',
    status_changed_at: null,
    maintenance: false,
    monitoring: true,
    monthly_cost_cents: null,
    currency: '',
    management_url: '',
    attributes: {},
    primary_ip: '203.0.113.10',
    agent: null,
    parent: null,
    location: null,
    children_count: 0,
    live: null,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  }
}

/** A tree node with children. */
export function node(
  id: string,
  kind: TreeNode['kind'],
  status: TreeNode['status'] = 'up',
  children: TreeNode[] = [],
): TreeNode {
  return { id, kind, subtype: '', name: id, status, children }
}
