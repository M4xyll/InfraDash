import type { RealtimeMessage, RealtimeTopic } from '@/api/types'

import { computeBackoff, DEFAULT_BACKOFF } from './backoff'
import type {
  ConnectionState,
  RealtimeDeps,
  RealtimeHandler,
  RealtimeSocket,
  TimerApi,
} from './types'

const OPEN = 1
const DEFAULT_PING_MS = 25_000

const browserTimers: TimerApi = {
  setTimeout: (fn, ms) => globalThis.setTimeout(fn, ms),
  clearTimeout: (id) => globalThis.clearTimeout(id as ReturnType<typeof setTimeout>),
  setInterval: (fn, ms) => globalThis.setInterval(fn, ms),
  clearInterval: (id) => globalThis.clearInterval(id as ReturnType<typeof setInterval>),
}

/**
 * Single WebSocket connection shared by the whole app.
 *
 * - Topic subscriptions are ref-counted: the first handler of a topic sends
 *   `subscribe`, the last one leaving sends `unsubscribe`.
 * - After any disconnect the manager reconnects with exponential backoff +
 *   jitter, fetching a fresh one-time ticket, and re-subscribes every topic.
 * - A ping is sent every 25 s to keep proxies from closing idle sockets.
 * - A 401/403 on the ticket request stops retries (state "closed") until
 *   `start()` is called again (after re-authentication).
 */
export class RealtimeManager {
  private readonly deps: Required<Omit<RealtimeDeps, 'isUnauthorized'>> &
    Pick<RealtimeDeps, 'isUnauthorized'>
  private readonly handlers = new Map<RealtimeTopic, Set<RealtimeHandler>>()
  private readonly stateListeners = new Set<() => void>()
  private state: ConnectionState = 'idle'
  private socket: RealtimeSocket | null = null
  private started = false
  private attempt = 0
  private generation = 0
  private retryTimer: unknown = null
  private pingTimer: unknown = null

  constructor(deps: RealtimeDeps) {
    this.deps = {
      timers: browserTimers,
      random: Math.random,
      pingIntervalMs: DEFAULT_PING_MS,
      backoff: DEFAULT_BACKOFF,
      ...deps,
    }
  }

  /** Current connection state. */
  getState = (): ConnectionState => this.state

  /** Subscribes to connection state changes. */
  subscribeState = (listener: () => void): (() => void) => {
    this.stateListeners.add(listener)
    return () => {
      this.stateListeners.delete(listener)
    }
  }

  /** Topics with at least one handler. */
  activeTopics(): RealtimeTopic[] {
    return [...this.handlers.keys()]
  }

  /** Starts (or resumes) the connection. Idempotent. */
  start(): void {
    if (this.started && this.state !== 'closed') return
    this.started = true
    this.attempt = 0
    void this.connect()
  }

  /** Closes the connection and stops reconnecting. Subscriptions are kept. */
  stop(): void {
    this.started = false
    this.generation++
    this.clearTimers()
    const socket = this.socket
    this.socket = null
    if (socket) this.closeSocket(socket)
    this.setState('idle')
  }

  /** Drops the current connection and connects again with a fresh ticket. */
  restart(): void {
    this.stop()
    this.start()
  }

  /** Skips the backoff wait (e.g. browser back online, tab visible again). */
  reconnectNow(): void {
    if (!this.started || this.state !== 'reconnecting' || this.retryTimer === null) return
    this.deps.timers.clearTimeout(this.retryTimer)
    this.retryTimer = null
    void this.connect()
  }

  /** Registers a handler for a topic. Returns the unsubscribe function. */
  subscribe(topic: RealtimeTopic, handler: RealtimeHandler): () => void {
    let set = this.handlers.get(topic)
    if (!set) {
      set = new Set()
      this.handlers.set(topic, set)
      this.send({ type: 'subscribe', topics: [topic] })
    }
    set.add(handler)
    let active = true
    return () => {
      if (!active) return
      active = false
      const current = this.handlers.get(topic)
      if (!current) return
      current.delete(handler)
      if (current.size === 0) {
        this.handlers.delete(topic)
        this.send({ type: 'unsubscribe', topics: [topic] })
      }
    }
  }

  private setState(next: ConnectionState): void {
    if (this.state === next) return
    this.state = next
    this.stateListeners.forEach((l) => l())
  }

  private send(frame: unknown): boolean {
    const socket = this.socket
    if (!socket || socket.readyState !== OPEN) return false
    try {
      socket.send(JSON.stringify(frame))
      return true
    } catch {
      return false
    }
  }

  private async connect(): Promise<void> {
    const generation = ++this.generation
    this.setState(
      this.attempt === 0 && this.state !== 'reconnecting' ? 'connecting' : 'reconnecting',
    )

    let ticket: string
    try {
      ticket = await this.deps.fetchTicket()
    } catch (error) {
      if (generation !== this.generation || !this.started) return
      if (this.deps.isUnauthorized?.(error)) {
        this.setState('closed')
        return
      }
      this.scheduleReconnect()
      return
    }
    if (generation !== this.generation || !this.started) return

    let socket: RealtimeSocket
    try {
      socket = this.deps.createSocket(this.deps.socketUrl(ticket))
    } catch {
      this.scheduleReconnect()
      return
    }
    this.socket = socket

    socket.onopen = () => {
      if (generation !== this.generation) return
      this.attempt = 0
      this.setState('open')
      const topics = this.activeTopics()
      if (topics.length > 0) this.send({ type: 'subscribe', topics })
      this.startPing()
    }
    socket.onmessage = (event: MessageEvent) => {
      if (generation !== this.generation) return
      this.dispatch(event.data)
    }
    socket.onclose = () => {
      if (generation !== this.generation) return
      this.socket = null
      this.stopPing()
      if (this.started) this.scheduleReconnect()
    }
    socket.onerror = () => {
      // A close event always follows; reconnection is handled there.
    }
  }

  private dispatch(raw: unknown): void {
    if (typeof raw !== 'string') return
    let frame: unknown
    try {
      frame = JSON.parse(raw)
    } catch {
      return
    }
    if (!frame || typeof frame !== 'object') return
    const message = frame as Partial<RealtimeMessage>
    if (message.type !== 'event' || !message.topic) return
    const set = this.handlers.get(message.topic)
    if (!set) return
    for (const handler of [...set]) {
      try {
        handler(message as RealtimeMessage)
      } catch (error) {
        console.error('[realtime] handler failed', error)
      }
    }
  }

  private scheduleReconnect(): void {
    if (!this.started) return
    this.setState('reconnecting')
    const delay = computeBackoff(this.attempt, this.deps.backoff, this.deps.random)
    this.attempt++
    if (this.retryTimer !== null) this.deps.timers.clearTimeout(this.retryTimer)
    this.retryTimer = this.deps.timers.setTimeout(() => {
      this.retryTimer = null
      void this.connect()
    }, delay)
  }

  private startPing(): void {
    this.stopPing()
    this.pingTimer = this.deps.timers.setInterval(() => {
      this.send({ type: 'ping' })
    }, this.deps.pingIntervalMs)
  }

  private stopPing(): void {
    if (this.pingTimer !== null) {
      this.deps.timers.clearInterval(this.pingTimer)
      this.pingTimer = null
    }
  }

  private clearTimers(): void {
    this.stopPing()
    if (this.retryTimer !== null) {
      this.deps.timers.clearTimeout(this.retryTimer)
      this.retryTimer = null
    }
  }

  private closeSocket(socket: RealtimeSocket): void {
    socket.onopen = null
    socket.onmessage = null
    socket.onclose = null
    socket.onerror = null
    try {
      socket.close(1000, 'client stop')
    } catch {
      // already closed
    }
  }
}
