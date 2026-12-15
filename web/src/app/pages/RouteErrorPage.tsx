import { Bug, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { isRouteErrorResponse, useRouteError } from 'react-router'

import { StatusScreen } from '@/components/layout/StatusScreen'
import { Button } from '@/components/ui/Button'

import { NotFoundPage } from './NotFoundPage'

/** A lazily loaded chunk failed to download (usually after a redeploy). */
function isChunkLoadError(error: unknown): boolean {
  return (
    error instanceof Error &&
    /dynamically imported module|Importing a module script failed|error loading dynamically/i.test(
      error.message,
    )
  )
}

/**
 * Error boundary of the router. Renders inside the shell for feature routes
 * and full screen at the root. Never shows stack traces to users; details go
 * to the console for operators.
 */
export function RouteErrorPage({ fullScreen = false }: { fullScreen?: boolean }) {
  const { t } = useTranslation()
  const error = useRouteError()
  if (isRouteErrorResponse(error) && error.status === 404)
    return <NotFoundPage fullScreen={fullScreen} />
  console.error(error)
  const stale = isChunkLoadError(error)
  return (
    <StatusScreen
      fullScreen={fullScreen}
      icon={<Bug />}
      title={stale ? t('layout:crash.updatedTitle') : t('layout:crash.title')}
      description={stale ? t('layout:crash.updatedDescription') : t('layout:crash.description')}
      actions={
        <Button variant="primary" icon={<RefreshCw />} onClick={() => window.location.reload()}>
          {t('layout:crash.reload')}
        </Button>
      }
    />
  )
}
