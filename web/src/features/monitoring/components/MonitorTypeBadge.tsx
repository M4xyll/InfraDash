import { useTranslation } from 'react-i18next'

import type { MonitorType } from '@/api/types'
import { Badge } from '@/components/ui/Badge'

import { MONITOR_TYPE_ICONS } from '../lib/typeIcons'

/** "ICMP" / "TCP" / "HTTP" with the type icon; the full name is in the title. */
export function MonitorTypeBadge({ type, className }: { type: MonitorType; className?: string }) {
  const { t } = useTranslation('monitoring')
  const Icon = MONITOR_TYPE_ICONS[type]
  return (
    <Badge
      variant="outline"
      icon={<Icon aria-hidden />}
      title={t(`types.${type}.name`)}
      className={className}
    >
      {t(`types.${type}.short`)}
    </Badge>
  )
}
