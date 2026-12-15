import { useTranslation } from 'react-i18next'

import type { Monitor } from '@/api/types'
import { Switch } from '@/components/ui/Switch'
import { notify } from '@/components/ui/toast'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useToggleMonitor } from '../api'

/** Pauses / resumes a monitor in place (optimistic). Read-only without monitoring:write. */
export function MonitorEnabledSwitch({
  monitor,
  size = 'sm',
}: {
  monitor: Pick<Monitor, 'id' | 'name' | 'enabled'>
  size?: 'sm' | 'md'
}) {
  const { t } = useTranslation('monitoring')
  const canWrite = usePermission(PERMISSIONS.monitoringWrite)
  const toggle = useToggleMonitor()
  return (
    <Switch
      size={size}
      checked={monitor.enabled}
      disabled={!canWrite}
      aria-label={t('monitor.enabledFor', { name: monitor.name })}
      onClick={(e) => e.stopPropagation()}
      onCheckedChange={(enabled) =>
        toggle.mutate(
          { id: monitor.id, enabled },
          {
            onSuccess: () =>
              notify.success(t(enabled ? 'toast.resumed' : 'toast.paused', { name: monitor.name })),
          },
        )
      }
    />
  )
}
