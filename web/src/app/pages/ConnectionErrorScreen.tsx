import { CloudOff, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { isConnectionError } from '@/api/errors'
import { StatusScreen } from '@/components/layout/StatusScreen'
import { Button } from '@/components/ui/Button'
import { describeError } from '@/lib/errorMessage'
import { useInterval } from '@/lib/hooks/useInterval'

/** Background retry cadence while the server is unreachable (visible tabs only). */
const AUTO_RETRY_MS = 10_000

export interface ConnectionErrorScreenProps {
  error: unknown
  onRetry: () => void
  retrying?: boolean
}

/**
 * Full-screen state when the session cannot be checked (server down, 5xx).
 * It retries on its own every 10 s while the tab is visible, so a server
 * restart recovers without a click.
 */
export function ConnectionErrorScreen({ error, onRetry, retrying }: ConnectionErrorScreenProps) {
  const { t } = useTranslation()
  useInterval(() => {
    if (!retrying && document.visibilityState === 'visible') onRetry()
  }, AUTO_RETRY_MS)
  const offline = isConnectionError(error)
  const described = describeError(error, t)
  return (
    <StatusScreen
      fullScreen
      icon={<CloudOff />}
      title={offline ? t('common:errors.connection.title') : described.title}
      description={offline ? t('common:errors.connection.description') : described.description}
      actions={
        <Button variant="primary" icon={<RefreshCw />} onClick={onRetry} loading={retrying}>
          {t('common:actions.retry')}
        </Button>
      }
    />
  )
}
