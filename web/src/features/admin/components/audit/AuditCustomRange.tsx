import { useTranslation } from 'react-i18next'

import { Field } from '@/components/ui/Field'
import { Input } from '@/components/ui/Input'

import { fromLocalInput, isInvertedRange, toLocalInput } from '../../lib/auditFilters'

export interface AuditCustomRangeProps {
  from: string | undefined
  to: string | undefined
  onChange: (from: string | null, to: string | null) => void
}

/** From/to pickers of the custom date range (local time, stored as UTC in the URL). */
export function AuditCustomRange({ from, to, onChange }: AuditCustomRangeProps) {
  const { t } = useTranslation('admin')
  const inverted = isInvertedRange(from, to)
  return (
    <div className="flex flex-wrap items-start gap-3 pt-2">
      <Field label={t('audit.filters.from')} className="w-full sm:w-56">
        <Input
          type="datetime-local"
          value={toLocalInput(from)}
          onChange={(e) => onChange(fromLocalInput(e.target.value), to ?? null)}
        />
      </Field>
      <Field
        label={t('audit.filters.to')}
        className="w-full sm:w-56"
        error={inverted ? t('audit.filters.invertedRange') : undefined}
      >
        <Input
          type="datetime-local"
          value={toLocalInput(to)}
          onChange={(e) => onChange(from ?? null, fromLocalInput(e.target.value))}
        />
      </Field>
    </div>
  )
}
