import { X } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

export interface FilterChipOption<V extends string = string> {
  value: V
  label: ReactNode
  /** Count shown in the chip (e.g. items per status). */
  count?: number
  /** Leading visual (StatusDot, icon). */
  icon?: ReactNode
}

interface BaseProps<V extends string> {
  options: readonly FilterChipOption<V>[]
  /** Label of the group, for screen readers. */
  label: string
  /** Shows an "All" chip that clears the selection (default true). */
  allLabel?: ReactNode | false
  className?: string
}

export type FilterChipsProps<V extends string = string> = BaseProps<V> &
  (
    | { multiple?: false; value: V | null; onChange: (value: V | null) => void }
    | { multiple: true; value: readonly V[]; onChange: (value: V[]) => void }
  )

/** Toggleable chips for one filter dimension (status, kind, source...). */
export function FilterChips<V extends string = string>(props: FilterChipsProps<V>) {
  const { t } = useTranslation()
  const { options, label, allLabel, className } = props
  const selected = new Set<string>(props.multiple ? props.value : props.value ? [props.value] : [])
  const noneSelected = selected.size === 0

  const toggle = (value: V) => {
    if (props.multiple) {
      const next = new Set(props.value)
      if (next.has(value)) next.delete(value)
      else next.add(value)
      props.onChange([...next])
    } else {
      props.onChange(props.value === value ? null : value)
    }
  }
  const clear = () => {
    if (props.multiple) props.onChange([])
    else props.onChange(null)
  }

  return (
    <div
      role="group"
      aria-label={label}
      className={cn('flex flex-wrap items-center gap-1.5', className)}
    >
      {allLabel !== false ? (
        <Chip pressed={noneSelected} onClick={clear}>
          {allLabel ?? t('common:filters.all')}
        </Chip>
      ) : null}
      {options.map((option) => (
        <Chip
          key={option.value}
          pressed={selected.has(option.value)}
          onClick={() => toggle(option.value)}
        >
          {option.icon}
          {option.label}
          {option.count !== undefined ? (
            <span className="numeric text-2xs text-fg-subtle group-aria-pressed:text-fg-muted">
              {option.count}
            </span>
          ) : null}
        </Chip>
      ))}
    </div>
  )
}

function Chip({
  pressed,
  onClick,
  children,
}: {
  pressed: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      onClick={onClick}
      className={cn(
        'group inline-flex h-7 items-center gap-1.5 rounded-full border px-2.5 text-xs font-medium transition-colors duration-150',
        pressed
          ? 'border-accent-line bg-accent-soft text-fg'
          : 'border-line bg-transparent text-fg-muted hover:border-line-strong hover:text-fg',
      )}
    >
      {children}
    </button>
  )
}

export interface ActiveFilter {
  key: string
  label: ReactNode
  onRemove: () => void
}

/** Removable chips summarising active filters, with "Clear all". */
export function ActiveFilters({
  filters,
  onClearAll,
  className,
}: {
  filters: readonly ActiveFilter[]
  onClearAll?: () => void
  className?: string
}) {
  const { t } = useTranslation()
  if (filters.length === 0) return null
  return (
    <div className={cn('flex flex-wrap items-center gap-1.5', className)}>
      {filters.map((f) => (
        <span
          key={f.key}
          className="inline-flex h-6 items-center gap-1 rounded-full border border-line bg-surface-2 pr-1 pl-2.5 text-xs text-fg"
        >
          {f.label}
          <button
            type="button"
            onClick={f.onRemove}
            aria-label={t('common:filters.remove')}
            className="grid size-4 place-items-center rounded-full text-fg-subtle hover:bg-surface-3 hover:text-fg"
          >
            <X className="size-3" aria-hidden />
          </button>
        </span>
      ))}
      {onClearAll && filters.length > 1 ? (
        <button
          type="button"
          onClick={onClearAll}
          className="text-xs text-fg-subtle underline-offset-2 hover:text-fg hover:underline"
        >
          {t('common:filters.clearAll')}
        </button>
      ) : null}
    </div>
  )
}
