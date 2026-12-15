import { RouterProvider } from 'react-router/dom'

import { AppErrorBoundary } from './AppErrorBoundary'
import { AppProviders } from './providers'
import { router } from './router'

/** The InfraDash web application. */
export function App() {
  return (
    <AppErrorBoundary>
      <AppProviders>
        <RouterProvider router={router} />
      </AppProviders>
    </AppErrorBoundary>
  )
}
