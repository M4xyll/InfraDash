/**
 * Shared query keys. Feature teams build their own keys in
 * features/<feature>/api.ts, but they MUST start with one of these roots so
 * that realtime invalidation and cross-feature refreshes keep working
 * (see src/api/README.md).
 */
export const queryRoots = {
  me: ['me'],
  setup: ['setup'],
  settings: ['settings'],
  system: ['system'],
  overview: ['overview'],
  search: ['search'],
  assets: ['assets'],
  locations: ['locations'],
  ipam: ['ipam'],
  storage: ['storage'],
  backups: ['backups'],
  agents: ['agents'],
  metrics: ['metrics'],
  bandwidth: ['bandwidth'],
  monitors: ['monitors'],
  status: ['status'],
  notifications: ['notifications'],
  integrations: ['integrations'],
  ddos: ['ddos'],
  energy: ['energy'],
  topology: ['topology'],
  users: ['users'],
  roles: ['roles'],
  permissions: ['permissions'],
  tokens: ['tokens'],
  audit: ['audit'],
  sessions: ['sessions'],
} as const

export type QueryRoot = keyof typeof queryRoots

/** Keys used by foundation hooks (shared by several features). */
export const queryKeys = {
  me: ['me'] as const,
  setupStatus: ['setup', 'status'] as const,
  publicSettings: ['settings', 'public'] as const,
  overview: ['overview'] as const,
  search: (q: string, limit: number) => ['search', { q, limit }] as const,
  liveMetrics: ['metrics', 'live'] as const,
}
