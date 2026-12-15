import { Eye, Save } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Tooltip } from '@/components/ui/Tooltip'
import { cn } from '@/lib/cn'

export interface SaveControlsProps {
  canWrite: boolean
  ready: boolean
  hasActive: boolean
  dirty: boolean
  saving: boolean
  autosave: boolean
  savedAt: number | null
  onSave: () => void
}

/**
 * Save button with the unsaved-changes indicator. Read-only users get a
 * "View only" badge: they can rearrange locally, nothing is saved.
 */
export function SaveControls({
  canWrite,
  ready,
  hasActive,
  dirty,
  saving,
  autosave,
  savedAt,
  onSave,
}: SaveControlsProps) {
  const { t } = useTranslation('topology')
  if (!canWrite) {
    return (
      <Tooltip content={t('layouts.viewOnlyHint')}>
        <Badge tone="neutral" size="md" icon={<Eye />} tabIndex={0}>
          {t('layouts.viewOnly')}
        </Badge>
      </Tooltip>
    )
  }

  const status = saving
    ? t('layouts.status.saving')
    : dirty
      ? autosave && hasActive
        ? t('layouts.status.pendingAutosave')
        : t('layouts.status.unsaved')
      : savedAt
        ? t('layouts.status.saved')
        : ''

  return (
    <div className="flex items-center gap-2">
      <Button
        size="sm"
        variant={dirty || !hasActive ? 'primary' : 'secondary'}
        icon={<Save />}
        loading={saving}
        disabled={!ready || (hasActive && !dirty && !saving)}
        onClick={onSave}
      >
        {hasActive ? t('layouts.save') : t('layouts.saveLayout')}
        {dirty ? (
          <span
            aria-hidden
            className={cn(
              'absolute -top-1 -right-1 size-2.5 rounded-full border-2 border-bg bg-degraded-solid',
            )}
          />
        ) : null}
      </Button>
      <span
        role="status"
        aria-live="polite"
        className={cn(
          'sr-only text-xs whitespace-nowrap xl:not-sr-only',
          dirty ? 'text-degraded' : 'text-fg-subtle',
        )}
      >
        {status}
      </span>
    </div>
  )
}
