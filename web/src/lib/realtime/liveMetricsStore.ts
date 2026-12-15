import type { BandwidthTotal, LiveMetrics } from '@/api/types'

type Listener = () => void

/**
 * In-memory store of the latest live sample per asset, fed by `metrics.live`
 * events and seeded by GET /metrics/live. Notifications are coalesced to one
 * per animation-free microtask so a burst of reports causes a single render.
 */
export class LiveMetricsStore {
  private readonly byAsset = new Map<string, LiveMetrics>()
  private readonly listeners = new Set<Listener>()
  private snapshot: ReadonlyMap<string, LiveMetrics> = new Map()
  private dirty = false
  private scheduled = false

  /** Replaces samples that are older than the given ones. */
  seed(items: readonly LiveMetrics[]): void {
    let changed = false
    for (const item of items) changed = this.put(item) || changed
    if (changed) this.emit()
  }

  /** Inserts a sample if it is not older than the stored one. */
  upsert(item: LiveMetrics): void {
    if (this.put(item)) this.emit()
  }

  /** Latest sample of an asset (stable reference until it changes). */
  get(assetId: string): LiveMetrics | undefined {
    return this.byAsset.get(assetId)
  }

  /** Immutable snapshot of all samples (new reference after each change). */
  getAll = (): ReadonlyMap<string, LiveMetrics> => {
    if (this.dirty) {
      this.snapshot = new Map(this.byAsset)
      this.dirty = false
    }
    return this.snapshot
  }

  subscribe = (listener: Listener): (() => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  /** Forgets everything (sign-out). */
  clear(): void {
    if (this.byAsset.size === 0) return
    this.byAsset.clear()
    this.dirty = true
    this.emit()
  }

  private put(item: LiveMetrics): boolean {
    const current = this.byAsset.get(item.asset_id)
    if (current && Date.parse(current.ts) > Date.parse(item.ts)) return false
    this.byAsset.set(item.asset_id, item)
    this.dirty = true
    return true
  }

  private emit(): void {
    if (this.scheduled) return
    this.scheduled = true
    queueMicrotask(() => {
      this.scheduled = false
      this.listeners.forEach((l) => l())
    })
  }
}

/**
 * Latest `bandwidth.total` value, null while the socket is down (see
 * metricsFeed.ts): a frozen total must not pass for a live one.
 */
export class BandwidthTotalStore {
  private value: BandwidthTotal | null = null
  private readonly listeners = new Set<Listener>()

  get = (): BandwidthTotal | null => this.value

  set(value: BandwidthTotal): void {
    if (this.value && Date.parse(this.value.ts) > Date.parse(value.ts)) return
    this.value = value
    this.listeners.forEach((l) => l())
  }

  clear(): void {
    if (this.value === null) return
    this.value = null
    this.listeners.forEach((l) => l())
  }

  subscribe = (listener: Listener): (() => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }
}

export const liveMetricsStore = new LiveMetricsStore()
export const bandwidthTotalStore = new BandwidthTotalStore()
