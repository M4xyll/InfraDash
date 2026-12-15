import { Plug } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { IntegrationType } from '@/api/types'
import { Dialog, DialogContent } from '@/components/ui/Dialog'
import { ErrorState } from '@/components/ui/ErrorState'

import { IntegrationCatalog } from './IntegrationCatalog'

export interface TypePickerDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  types: readonly IntegrationType[] | undefined
  counts: Record<string, number>
  loading: boolean
  error: unknown
  onRetry: () => void
  onSelect: (type: IntegrationType) => void
}

/** "Add integration": choose a type, then the create sheet opens. */
export function TypePickerDialog({
  open,
  onOpenChange,
  types,
  counts,
  loading,
  error,
  onRetry,
  onSelect,
}: TypePickerDialogProps) {
  const { t } = useTranslation('integrations')
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        size="xl"
        icon={<Plug />}
        title={t('picker.title')}
        description={t('picker.description')}
      >
        {error ? (
          <ErrorState error={error} onRetry={onRetry} size="compact" />
        ) : (
          <IntegrationCatalog
            types={types}
            counts={counts}
            loading={loading}
            onSelect={onSelect}
            columns="compact"
          />
        )}
      </DialogContent>
    </Dialog>
  )
}
