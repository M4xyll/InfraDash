import { ReactQueryDevtools } from '@tanstack/react-query-devtools'

/** Development-only tooling, loaded lazily by AppProviders. */
export default function DevTools() {
  return <ReactQueryDevtools buttonPosition="bottom-left" />
}
