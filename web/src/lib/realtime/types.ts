import type { RealtimeMessage, RealtimeTopic } from '@/api/types'

/**
 * Connection lifecycle:
 * - idle: not started (signed out);
 * - connecting: first connection attempt;
 * - open: socket open and subscribed;
 * - reconnecting: connection lost, waiting for the next backoff attempt;
 * - closed: stopped because the session is not authorised (needs restart).
 */
export type ConnectionState = 'idle' | 'connecting' | 'open' | 'reconnecting' | 'closed'

export type RealtimeHandler = (message: RealtimeMessage) => void

/** The subset of the WebSocket API the manager relies on (mockable in tests). */
export interface RealtimeSocket {
  readonly readyState: number
  send(data: string): void
  close(code?: number, reason?: string): void
  onopen: ((event: Event) => void) | null
  onmessage: ((event: MessageEvent) => void) | null
  onclose: ((event: CloseEvent) => void) | null
  onerror: ((event: Event) => void) | null
}

export interface TimerApi {
  setTimeout(fn: () => void, ms: number): unknown
  clearTimeout(id: unknown): void
  setInterval(fn: () => void, ms: number): unknown
  clearInterval(id: unknown): void
}

export interface RealtimeDeps {
  /** Obtains a one-time ticket (POST /realtime/ticket). */
  fetchTicket(): Promise<string>
  /** Opens a socket (default: `new WebSocket(url)`). */
  createSocket(url: string): RealtimeSocket
  /** Builds the ws(s):// URL for a ticket. */
  socketUrl(ticket: string): string
  timers?: TimerApi
  random?: () => number
  /** Keep-alive ping interval, default 25 s. */
  pingIntervalMs?: number
  /** Backoff bounds, default 1 s → 30 s. */
  backoff?: { baseMs: number; maxMs: number }
  /** Whether a ticket error means "not authorised" (stop retrying). */
  isUnauthorized?(error: unknown): boolean
}

export type { RealtimeTopic }
