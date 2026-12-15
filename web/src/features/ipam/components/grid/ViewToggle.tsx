import { LayoutGrid, List } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

export type AddressMapView = 'grid' | 'list'

/** Grid / list segmented switch. */
export function ViewToggle({
  value,
  onChange,
}: {
  value: AddressMapView
  onChange: (view: AddressMapView) => void
}) {
  const { t } = useTranslation('ipam')
  const options = [
    { value: 'grid' as const, label: t('grid.view.grid'), icon: LayoutGrid },
    { value: 'list' as const, label: t('grid.view.list'), icon: List },
  ]
  return (
    <div
      role="group"
      aria-label={t('grid.view.label')}
      className="inline-flex rounded-md border border-line bg-surface-inset p-0.5"
    >
      {options.map(({ value: v, label, icon: Icon }) => (
        <button
          key={v}
          type="button"
          aria-pressed={value === v}
          onClick={() => onChange(v)}
          className={cn(
            'inline-flex h-7 items-center gap-1.5 rounded-sm px-2.5 text-xs font-medium transition-colors duration-150',
            value === v ? 'bg-surface-3 text-fg shadow-xs' : 'text-fg-subtle hover:text-fg',
          )}
        >
          <Icon aria-hidden className="size-3.5" />
          {label}
        </button>
      ))}
    </div>
  )
}
