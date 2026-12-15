import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'

import { auditActionId } from '../../lib/auditFilters'

/** Human description of an action code ("user.create" → "Created a user"); '' when unknown. */
export function useAuditActionLabel(): (action: string) => string {
  const { t } = useTranslation('admin')
  return useCallback(
    (action: string) => t(`audit.actions.${auditActionId(action)}`, { defaultValue: '' }),
    [t],
  )
}
