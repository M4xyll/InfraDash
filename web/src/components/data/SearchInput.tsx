import { Search, X } from 'lucide-react'
import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/Input'
import { cn } from '@/lib/cn'

export interface SearchInputProps {
  /** Committed value (e.g. the `q` URL param). */
  value: string
  /** Called with the debounced value. */
  onChange: (value: string) => void
  placeholder?: string
  /** Debounce delay (default 300 ms). */
  delayMs?: number
  /** Focus with the "/" key (default false; enable for the main list of a page). */
  slashShortcut?: boolean
  className?: string
  'aria-label'?: string
}

/** Debounced search field with clear button. */
export function SearchInput({
  value,
  onChange,
  placeholder,
  delayMs = 300,
  slashShortcut = false,
  className,
  'aria-label': ariaLabel,
}: SearchInputProps) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState(value)
  const [lastValue, setLastValue] = useState(value)
  const inputRef = useRef<HTMLInputElement>(null)

  // Follow external changes (back/forward, "clear filters").
  if (value !== lastValue) {
    setLastValue(value)
    setDraft(value)
  }

  const commit = useEffectEvent((next: string) => onChange(next))
  useEffect(() => {
    if (draft === value) return
    const id = window.setTimeout(() => commit(draft.trim()), delayMs)
    return () => window.clearTimeout(id)
  }, [draft, value, delayMs])

  useEffect(() => {
    if (!slashShortcut) return
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null
      const typing =
        target && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName))
      if (e.key === '/' && !typing && !e.metaKey && !e.ctrlKey) {
        e.preventDefault()
        inputRef.current?.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [slashShortcut])

  return (
    <div className={cn('relative w-full sm:w-64', className)}>
      <Input
        ref={inputRef}
        type="search"
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && draft) {
            e.stopPropagation()
            setDraft('')
            onChange('')
          }
        }}
        placeholder={placeholder ?? t('common:actions.search')}
        aria-label={ariaLabel ?? placeholder ?? t('common:actions.search')}
        prefix={<Search />}
        className="pr-8 [&::-webkit-search-cancel-button]:hidden"
        autoComplete="off"
        spellCheck={false}
      />
      {draft ? (
        <button
          type="button"
          aria-label={t('common:actions.clear')}
          onClick={() => {
            setDraft('')
            onChange('')
            inputRef.current?.focus()
          }}
          className="absolute top-1/2 right-1.5 grid size-5 -translate-y-1/2 place-items-center rounded-xs text-fg-subtle hover:bg-surface-3 hover:text-fg"
        >
          <X className="size-3.5" aria-hidden />
        </button>
      ) : slashShortcut ? (
        <kbd className="pointer-events-none absolute top-1/2 right-2 hidden h-4.5 -translate-y-1/2 items-center rounded-xs border border-line px-1 text-2xs text-fg-faint sm:inline-flex">
          /
        </kbd>
      ) : null}
    </div>
  )
}
