import { CircleCheck, CircleX } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/Badge'

/** Success or failure of an audited action (icon + label, never colour alone). */
export function AuditResultBadge({ success }: { success: boolean }) {
  const { t } = useTranslation('admin')
  return success ? (
    <Badge tone="up" icon={<CircleCheck />}>
      {t('audit.result.success')}
    </Badge>
  ) : (
    <Badge tone="down" icon={<CircleX />}>
      {t('audit.result.failure')}
    </Badge>
  )
}
