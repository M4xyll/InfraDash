import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { RealtimeMessage } from '@/api/types'

import { RealtimeManager } from './manager'
import type { RealtimeSocket } from './types'

/** Minimal controllable WebSocket double. */
class MockSocket implements RealtimeSocket {
  static instances: MockSocket[] = []
  readonly url: string
  readyState = 0
  readonly sent: unknown[] = []
  closed = false
  onopen: ((event: Event) => void) | null = null
  onmessage: ((event: MessageEvent) => void) | null = null
  onclose: ((event: CloseEvent) => void) | null = null
  onerror: ((event: Event) => void) | null = null

  constructor(url: string) {
    this.url = url
    MockSocket.instances.push(this)
  }

  send(data: string): void {
    this.sent.push(JSON.parse(data))
  }

  close(): void {
    this.closed = true
    this.readyState = 3
  }

  /** Server accepted the connection. */
  open(): void {
    this.readyState = 1
    this.onopen?.(new Event('open'))
  }

  /** Server (or network) dropped the connection. */
  drop(): void {
    this.readyState = 3
    this.onclose?.(new CloseEvent('close'))
  }

  emit(frame: unknown): void {
    this.onmessage?.(
      new MessageEvent('message', {
        data: typeof frame === 'string' ? frame : JSON.stringify(frame),
      }),
    )
  }
}

const latest = (): MockSocket => {
  const socket = MockSocket.instances.at(-1)
  if (!socket) throw new Error('no socket created')
  return socket
}

function event(topic: RealtimeMessage['topic'], name: string, data: unknown = {}): RealtimeMessage {
  return { type: 'event', topic, event: name, data, at: '2026-12-15T12:00:00Z' }
}

let tickets = 0
let fetchTicket = vi.fn(() => Promise.resolve(`t${++tickets}`))

function createManager(overrides: Partial<ConstructorParameters<typeof RealtimeManager>[0]> = {}) {
  return new RealtimeManager({
    fetchTicket,
    createSocket: (url) => new MockSocket(url),
    socketUrl: (ticket) => `ws://test/ws?ticket=${ticket}`,
    random: () => 0,
    backoff: { baseMs: 1000, maxMs: 8000 },
    isUnauthorized: (error) => error instanceof Error && error.message === '401',
    ...overrides,
  })
}

/** Lets the ticket promise resolve. */
const flush = () => vi.advanceTimersByTimeAsync(0)

beforeEach(() => {
  vi.useFakeTimers()
  MockSocket.instances = []
  tickets = 0
  fetchTicket = vi.fn(() => Promise.resolve(`t${++tickets}`))
})

afterEach(() => {
  vi.useRealTimers()
})

describe('RealtimeManager', () => {
  it('connects with a fresh ticket and reports its state', async () => {
    const manager = createManager()
    const states: string[] = []
    manager.subscribeState(() => states.push(manager.getState()))
    manager.start()
    expect(manager.getState()).toBe('connecting')
    await flush()
    expect(latest().url).toBe('ws://test/ws?ticket=t1')
    latest().open()
    expect(manager.getState()).toBe('open')
    expect(states).toEqual(['connecting', 'open'])
    manager.stop()
  })

  it('subscribes once per topic and unsubscribes after the last handler', async () => {
    const manager = createManager()
    manager.start()
    await flush()
    const socket = latest()
    socket.open()

    const a = vi.fn()
    const b = vi.fn()
    const offA = manager.subscribe('status', a)
    const offB = manager.subscribe('status', b)
    expect(socket.sent).toEqual([{ type: 'subscribe', topics: ['status'] }])

    socket.emit(event('status', 'asset.status_changed'))
    expect(a).toHaveBeenCalledTimes(1)
    expect(b).toHaveBeenCalledTimes(1)

    offA()
    offA() // idempotent
    expect(socket.sent).toHaveLength(1)
    offB()
    expect(socket.sent.at(-1)).toEqual({ type: 'unsubscribe', topics: ['status'] })
    expect(manager.activeTopics()).toEqual([])
    manager.stop()
  })

  it('sends subscriptions registered before the socket opened in one frame', async () => {
    const manager = createManager()
    manager.subscribe('status', vi.fn())
    manager.subscribe('ddos', vi.fn())
    manager.start()
    await flush()
    latest().open()
    expect(latest().sent).toEqual([{ type: 'subscribe', topics: ['status', 'ddos'] }])
    manager.stop()
  })

  it('routes events by topic and survives bad frames and failing handlers', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const manager = createManager()
    const status = vi.fn(() => {
      throw new Error('handler bug')
    })
    const ddos = vi.fn()
    manager.subscribe('status', status)
    manager.subscribe('ddos', ddos)
    manager.start()
    await flush()
    const socket = latest()
    socket.open()

    socket.emit('not json')
    socket.emit({ type: 'pong' })
    socket.emit(event('ddos', 'ddos.event_started'))
    socket.emit(event('status', 'asset.status_changed'))
    expect(ddos).toHaveBeenCalledTimes(1)
    expect(status).toHaveBeenCalledTimes(1)
    expect(errorSpy).toHaveBeenCalledTimes(1)
    manager.stop()
  })

  it('pings every 25 seconds while open', async () => {
    const manager = createManager()
    manager.start()
    await flush()
    const socket = latest()
    socket.open()
    await vi.advanceTimersByTimeAsync(25_000)
    expect(socket.sent).toEqual([{ type: 'ping' }])
    await vi.advanceTimersByTimeAsync(50_000)
    expect(socket.sent).toHaveLength(3)
    manager.stop()
  })

  it('reconnects with backoff and resubscribes', async () => {
    const manager = createManager()
    const handler = vi.fn()
    manager.subscribe('inventory', handler)
    manager.start()
    await flush()
    latest().open()

    latest().drop()
    expect(manager.getState()).toBe('reconnecting')
    // random() = 0 → half of the 1 s base delay.
    await vi.advanceTimersByTimeAsync(499)
    expect(fetchTicket).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(fetchTicket).toHaveBeenCalledTimes(2)
    expect(MockSocket.instances).toHaveLength(2)

    // The second attempt fails too: the delay doubles.
    latest().drop()
    await vi.advanceTimersByTimeAsync(999)
    expect(MockSocket.instances).toHaveLength(2)
    await vi.advanceTimersByTimeAsync(1)
    expect(MockSocket.instances).toHaveLength(3)

    latest().open()
    expect(manager.getState()).toBe('open')
    expect(latest().sent).toEqual([{ type: 'subscribe', topics: ['inventory'] }])
    latest().emit(event('inventory', 'inventory.changed'))
    expect(handler).toHaveBeenCalledTimes(1)
    manager.stop()
  })

  it('retries when the ticket request fails, and stops when unauthorised', async () => {
    fetchTicket.mockRejectedValueOnce(new Error('network'))
    const manager = createManager()
    manager.start()
    await flush()
    expect(manager.getState()).toBe('reconnecting')
    await vi.advanceTimersByTimeAsync(500)
    expect(fetchTicket).toHaveBeenCalledTimes(2)
    latest().open()
    expect(manager.getState()).toBe('open')

    fetchTicket.mockRejectedValueOnce(new Error('401'))
    latest().drop()
    await vi.advanceTimersByTimeAsync(500)
    expect(manager.getState()).toBe('closed')
    await vi.advanceTimersByTimeAsync(60_000)
    expect(fetchTicket).toHaveBeenCalledTimes(3)

    // A new start (after signing in again) resumes.
    manager.start()
    await flush()
    expect(fetchTicket).toHaveBeenCalledTimes(4)
    manager.stop()
  })

  it('reconnectNow skips the backoff wait', async () => {
    const manager = createManager({ random: () => 1 })
    manager.start()
    await flush()
    latest().open()
    latest().drop()
    manager.reconnectNow()
    await flush()
    expect(fetchTicket).toHaveBeenCalledTimes(2)
    manager.stop()
  })

  it('stop closes the socket and cancels reconnection', async () => {
    const manager = createManager()
    manager.start()
    await flush()
    const socket = latest()
    socket.open()
    manager.stop()
    expect(socket.closed).toBe(true)
    expect(manager.getState()).toBe('idle')
    await vi.advanceTimersByTimeAsync(60_000)
    expect(fetchTicket).toHaveBeenCalledTimes(1)
  })

  it('ignores a ticket that arrives after stop', async () => {
    let resolve: (ticket: string) => void = () => undefined
    fetchTicket.mockImplementationOnce(() => new Promise<string>((r) => (resolve = r)))
    const manager = createManager()
    manager.start()
    manager.stop()
    resolve('late')
    await flush()
    expect(MockSocket.instances).toHaveLength(0)
  })
})
