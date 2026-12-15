import { Command } from 'cmdk'
import { Check, ChevronsUpDown, X } from 'lucide-react'
import { useId, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { useFieldControl } from './fieldContext'
import { controlBase, controlSizes, type ControlSize } from './inputStyles'
import { Popover, PopoverContent, PopoverTrigger } from './Popover'
import { Spinner } from './Spinner'

export interface ComboboxOption {
  value: string
  label: string
  description?: ReactNode
  icon?: ReactNode
  /** Extra text matched by client-side filtering. */
  keywords?: string[]
  disabled?: boolean
}

export interface ComboboxProps {
  value: string | null
  onChange: (value: string | null, option: ComboboxOption | null) => void
  options: readonly ComboboxOption[]
  /**
   * Async mode: called with the search text; the parent fetches and passes
   * the results as `options`. Client-side filtering is disabled.
   */
  onSearchChange?: (query: string) => void
  loading?: boolean
  /** Label of the current value when it is not in `options` (async mode). */
  selectedLabel?: ReactNode
  placeholder?: ReactNode
  searchPlaceholder?: string
  emptyText?: ReactNode
  /** Allows clearing back to null. */
  clearable?: boolean
  size?: ControlSize
  disabled?: boolean
  id?: string
  className?: string
  'aria-label'?: string
  'aria-invalid'?: boolean
  'aria-describedby'?: string
  onBlur?: () => void
  renderOption?: (option: ComboboxOption) => ReactNode
}

/** Searchable select (cmdk in a popover). Works with local or server-side search. */
export function Combobox({
  value,
  onChange,
  options,
  onSearchChange,
  loading,
  selectedLabel,
  placeholder,
  searchPlaceholder,
  emptyText,
  clearable,
  size = 'md',
  className,
  onBlur,
  renderOption,
  'aria-label': ariaLabel,
  ...props
}: ComboboxProps) {
  const { t } = useTranslation()
  const field = useFieldControl(props)
  const contentId = useId()
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const selected = options.find((o) => o.value === value) ?? null
  const async = Boolean(onSearchChange)

  const setOpenState = (next: boolean) => {
    setOpen(next)
    if (!next) {
      onBlur?.()
      if (search) {
        setSearch('')
        onSearchChange?.('')
      }
    }
  }

  return (
    <Popover open={open} onOpenChange={setOpenState}>
      <div className={cn('relative w-full', className)}>
        <PopoverTrigger asChild>
          <button
            type="button"
            role="combobox"
            aria-expanded={open}
            aria-controls={contentId}
            aria-haspopup="listbox"
            aria-label={ariaLabel}
            id={field.id}
            aria-describedby={field['aria-describedby']}
            aria-invalid={field['aria-invalid']}
            disabled={field.disabled}
            className={cn(
              controlBase,
              controlSizes[size],
              'flex items-center gap-2 pr-8 text-left',
              !value && 'text-fg-faint',
            )}
          >
            {selected?.icon ? (
              <span className="flex text-fg-subtle [&_svg]:size-4">{selected.icon}</span>
            ) : null}
            <span className="truncate">
              {selected ? selected.label : value ? (selectedLabel ?? value) : placeholder}
            </span>
          </button>
        </PopoverTrigger>
        {clearable && value && !field.disabled ? (
          <button
            type="button"
            aria-label={t('common:actions.clear')}
            onClick={() => onChange(null, null)}
            className="absolute top-1/2 right-7 grid size-5 -translate-y-1/2 place-items-center rounded-xs text-fg-subtle hover:text-fg"
          >
            <X className="size-3.5" aria-hidden />
          </button>
        ) : null}
        <ChevronsUpDown
          aria-hidden
          className="pointer-events-none absolute top-1/2 right-2.5 size-3.5 -translate-y-1/2 text-fg-subtle"
        />
      </div>
      <PopoverContent
        id={contentId}
        className="w-(--radix-popover-trigger-width) min-w-56 p-0"
        align="start"
      >
        <Command shouldFilter={!async} loop className="flex flex-col">
          <div className="flex items-center gap-2 border-b border-line-subtle px-2.5">
            <Command.Input
              value={search}
              onValueChange={(q) => {
                setSearch(q)
                onSearchChange?.(q)
              }}
              placeholder={searchPlaceholder ?? t('common:actions.search')}
              className="h-9 flex-1 bg-transparent text-sm text-fg outline-none placeholder:text-fg-faint"
            />
            {loading ? <Spinner size={14} label={null} className="text-fg-subtle" /> : null}
          </div>
          <Command.List className="max-h-64 overflow-y-auto p-1">
            <Command.Empty className="px-2 py-6 text-center text-sm text-fg-subtle">
              {loading ? t('common:state.loading') : (emptyText ?? t('common:empty.noResults'))}
            </Command.Empty>
            {options.map((option) => (
              <Command.Item
                key={option.value}
                value={option.value}
                keywords={[option.label, ...(option.keywords ?? [])]}
                disabled={option.disabled}
                onSelect={() => {
                  onChange(option.value, option)
                  setOpenState(false)
                }}
                className={cn(
                  'flex cursor-default items-center gap-2 rounded-sm px-2 py-1.5 text-sm text-fg select-none',
                  'data-[disabled=true]:opacity-50 data-[selected=true]:bg-accent-soft',
                )}
              >
                {renderOption ? (
                  renderOption(option)
                ) : (
                  <>
                    {option.icon ? (
                      <span className="flex text-fg-subtle [&_svg]:size-4">{option.icon}</span>
                    ) : null}
                    <span className="flex min-w-0 flex-1 flex-col">
                      <span className="truncate">{option.label}</span>
                      {option.description ? (
                        <span className="truncate text-xs text-fg-subtle">
                          {option.description}
                        </span>
                      ) : null}
                    </span>
                  </>
                )}
                {option.value === value ? (
                  <Check className="size-3.5 text-accent-ink" aria-hidden />
                ) : null}
              </Command.Item>
            ))}
          </Command.List>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
