import type { AssetStatus, BandwidthPoint } from '@/api/types'

/** Deterministic pseudo-random generator so the style guide never flickers. */
function seeded(seed: number) {
  let s = seed
  return () => {
    s = (s * 16807) % 2147483647
    return (s - 1) / 2147483646
  }
}

const HOUR = 3_600_000
const BASE = Date.UTC(2026, 11, 15, 12, 0, 0)

/** 24 h of bandwidth at 15-minute resolution, with a daily curve and a burst. */
export const demoBandwidth: BandwidthPoint[] = (() => {
  const rand = seeded(7)
  return Array.from({ length: 97 }, (_, i) => {
    const t = BASE - (96 - i) * 0.25 * HOUR
    const daily = 0.55 + 0.35 * Math.sin((i / 96) * Math.PI * 2 - Math.PI / 2)
    const burst = i > 70 && i < 76 ? 2.2 : 1
    return {
      ts: new Date(t).toISOString(),
      rx_bps: Math.round((420e6 * daily + 60e6 * rand()) * burst),
      tx_bps: Math.round(180e6 * daily + 40e6 * rand()),
    }
  })
})()

export interface CpuPoint {
  ts: string
  cpu: number
  memory: number
  iowait: number
}

/** CPU / memory / iowait percentages for the line and area demos. */
export const demoCpu: CpuPoint[] = (() => {
  const rand = seeded(42)
  return Array.from({ length: 60 }, (_, i) => ({
    ts: new Date(BASE - (59 - i) * 60_000).toISOString(),
    cpu: Math.round(22 + 18 * Math.sin(i / 6) + 10 * rand()),
    memory: Math.round(61 + 4 * Math.sin(i / 15) + 2 * rand()),
    iowait: Number((3 + 1.5 * Math.sin(i / 4) + 1.2 * rand()).toFixed(1)),
  }))
})()

export const demoSparkline = demoCpu.map((p) => p.cpu)

export interface DemoServer {
  id: string
  name: string
  status: AssetStatus
  ip: string
  location: string
  cpu: number
  memoryUsed: number
  memoryTotal: number
  tags: string[]
  lastSeen: string
}

/** Last-seen offsets per demo server: live agents, one stale down host, idle ones. */
const SEEN_AGO_MS = [8_000, 21_000, 95_000, 12_000, 14 * 60_000, 4_000, 3 * HOUR, 2 * 24 * HOUR]
const LOADED_AT = Date.now()

const NAMES = [
  'pve-par-01',
  'pve-par-02',
  'backup-gra-01',
  'edge-fra-01',
  'db-par-01',
  'k8s-node-03',
  'mail-01',
  'git-01',
]
const STATUSES: AssetStatus[] = [
  'up',
  'up',
  'degraded',
  'up',
  'down',
  'up',
  'maintenance',
  'unknown',
]
const LOCATIONS = [
  'Paris DC2',
  'Paris DC2',
  'Gravelines',
  'Frankfurt',
  'Paris DC2',
  'Roubaix',
  'Roubaix',
  'Homelab',
]
const TAGS = [
  ['proxmox', 'prod'],
  ['proxmox', 'prod'],
  ['backup'],
  ['edge', 'anycast'],
  ['postgres', 'prod', 'critical'],
  ['k8s'],
  ['mail'],
  ['homelab'],
]

/** Rows for the DataTable demo. */
export const demoServers: DemoServer[] = NAMES.map((name, i) => ({
  id: `00000000-0000-4000-8000-00000000000${i}`,
  name,
  status: STATUSES[i] ?? 'unknown',
  ip: `203.0.113.${10 + i * 7}`,
  location: LOCATIONS[i] ?? 'Homelab',
  cpu: [34, 12, 81, 7, 0, 55, 3, 18][i] ?? 0,
  memoryUsed: ([96, 40, 28, 6, 0, 22, 3, 5][i] ?? 0) * 1024 ** 3,
  memoryTotal: ([128, 128, 32, 16, 64, 32, 8, 16][i] ?? 1) * 1024 ** 3,
  tags: TAGS[i] ?? [],
  lastSeen: new Date(LOADED_AT - (SEEN_AGO_MS[i] ?? 0)).toISOString(),
}))
