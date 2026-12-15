import { LayoutGrid, ListTree, Rows3, type LucideIcon } from 'lucide-react'
import { ToggleGroup } from 'radix-ui'
import { useTranslation } from 'react-i18next'

import { Tooltip } from '@/components/ui/Tooltip'
import { cn } from '@/lib/cn'

import type { ListView } from '../../lib/viewMode'

const ICONS: Record<ListView, LucideIcon> = { table: Rows3, cards: LayoutGrid, tree: ListTree }

/** Segmented control switching between table, cards and tree presentations. */
export function ViewToggle({
  value,
  onChange,
  views,
  className,
}: {
  value: ListView
  onChange: (view: ListView) => void
  views: readonly ListView[]
  className?: string
}) {
  const { t } = useTranslation('inventory')
  return (
    <ToggleGroup.Root
      type="single"
      value={value}
      onValueChange={(v) => {
        if (v) onChange(v as ListView)
      }}
      aria-label={t('views.label')}
      className={cn(
        'inline-flex items-center rounded-md border border-line bg-surface-inset p-0.5',
        className,
      )}
    >
      {views.map((view) => {
        const Icon = ICONS[view]
        return (
          <Tooltip key={view} content={t(`views.${view}`)}>
            <ToggleGroup.Item
              value={view}
              aria-label={t(`views.${view}`)}
              className={cn(
                'grid h-7 w-8 place-items-center rounded-sm text-fg-subtle transition-colors duration-150 hover:text-fg',
                'data-[state=on]:bg-surface-3 data-[state=on]:text-fg data-[state=on]:shadow-sm',
              )}
            >
              <Icon className="size-4" aria-hidden />
            </ToggleGroup.Item>
          </Tooltip>
        )
      })}
    </ToggleGroup.Root>
  )
}
