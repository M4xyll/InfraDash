import { useTranslation } from 'react-i18next'

import type { EnergySourceStatus } from '@/api/types'
import { StatusDot } from '@/components/data/StatusDot'
import { Badge } from '@/components/ui/Badge'
import { Tooltip } from '@/components/ui/Tooltip'
import { statusTone } from '@/lib/status'

/**
 * Polling state of a power source. Tones follow the integration statuses
 * (same four values); the labels are the module's own ("Reporting" reads
 * better than "Connected" for a power meter). The last error, when given,
 * is in the tooltip and announced with the label.
 */
export function EnergyStatusBadge({
  status,
  lastError,
}: {
  status: EnergySourceStatus
  lastError?: string
}) {
  const { t } = useTranslation('energy')
  const tone = statusTone('integration', status)
  const error = status === 'error' && lastError ? lastError : ''
  const badge = (
    <Badge tone={tone} className="gap-1.5" tabIndex={error ? 0 : undefined}>
      <span className="flex items-center gap-1.5">
        <StatusDot tone={tone} size="sm" />
        {t(`status.${status}`)}
        {error ? <span className="sr-only">: {error}</span> : null}
      </span>
    </Badge>
  )
  return error ? <Tooltip content={error}>{badge}</Tooltip> : badge
}
