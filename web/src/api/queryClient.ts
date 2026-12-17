import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'

import { hasCode, isApiError } from './errors'
import { queryKeys } from './queryKeys'

/** Per-query/mutation options understood by the foundation. */
interface InfraDashMeta extends Record<string, unknown> {
  /** Set to false to disable the default error toast of a mutation. */
  errorToast?: boolean
}

declare module '@tanstack/react-query' {
  interface Register {
    defaultError: Error
    queryMeta: InfraDashMeta
    mutationMeta: InfraDashMeta
  }
}

/** 4xx errors are deterministic: never retry them. */
export function shouldRetry(failureCount: number, error: unknown): boolean {
  if (isApiError(error) && error.isClientError) return false
  return failureCount < 2
}

export interface CreateQueryClientOptions {
  /** Called for failed mutations unless `meta.errorToast === false`. */
  onMutationError?: (error: unknown) => void
}

/** Builds the app QueryClient with InfraDash defaults. */
export function createQueryClient(options: CreateQueryClientOptions = {}): QueryClient {
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({
      // Another administrator switched a module off: reload the switches so
      // the module's pages and widgets disappear instead of erroring.
      onError: (error) => {
        if (hasCode(error, 'module_disabled')) {
          void client.invalidateQueries({ queryKey: queryKeys.publicSettings })
        }
      },
    }),
    mutationCache: new MutationCache({
      onError: (error, _variables, _context, mutation) => {
        if (mutation.meta?.errorToast === false) return
        options.onMutationError?.(error)
      },
    }),
    defaultOptions: {
      queries: {
        staleTime: 15_000,
        gcTime: 5 * 60_000,
        retry: shouldRetry,
        retryDelay: (attempt) => Math.min(1000 * 2 ** attempt, 8000),
        refetchOnWindowFocus: true,
      },
      mutations: {
        retry: false,
      },
    },
  })
  return client
}
