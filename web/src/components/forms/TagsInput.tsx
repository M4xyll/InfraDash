import { X } from 'lucide-react'
import { useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { normalizeTag, TAG_LIMITS } from './tags'

export interface TagsInputProps {
  value: readonly string[]
  onChange: (tags: string[]) => void
  onBlur?: () => void
  /** Suggestions offered while typing (e.g. from GET /assets/tags). */
  suggestions?: readonly string[]
  placeholder?: string
  id?: string
  disabled?: boolean
  maxTags?: number
  className?: string
  'aria-invalid'?: boolean
  'aria-describedby'?: string
}

/**
 * Tag editor: Enter, comma or space adds a tag; Backspace on an empty field
 * removes the last one; pasted lists are split. Tags are normalised to the
 * API format (lower-case, [a-z0-9._:-], ≤ 48 chars).
 */
export function TagsInput({
  value,
  onChange,
  onBlur,
  suggestions = [],
  placeholder,
  id,
  disabled,
  maxTags = TAG_LIMITS.maxTags,
  className,
  ...aria
}: TagsInputProps) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState('')
  const listId = id ? `${id}-suggestions` : undefined

  const add = (raw: string) => {
    const tags = raw
      .split(/[\s,;]+/)
      .map(normalizeTag)
      .filter((tag): tag is string => Boolean(tag))
    if (tags.length === 0) return
    const next = [...value]
    for (const tag of tags) if (!next.includes(tag) && next.length < maxTags) next.push(tag)
    onChange(next)
    setDraft('')
  }

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter' || e.key === ',' || e.key === ' ' || e.key === 'Tab') {
      if (draft.trim()) {
        if (e.key !== 'Tab') e.preventDefault()
        add(draft)
      }
    } else if (e.key === 'Backspace' && !draft && value.length > 0) {
      onChange(value.slice(0, -1))
    }
  }

  const available = suggestions.filter((s) => !value.includes(s))

  return (
    <div
      className={cn(
        'flex min-h-8 w-full flex-wrap items-center gap-1 rounded-md border border-line bg-surface-inset px-1.5 py-1 shadow-xs',
        'transition-[border-color,box-shadow] focus-within:border-accent focus-within:ring-3 focus-within:ring-accent/20',
        aria['aria-invalid'] && 'border-down/70',
        disabled && 'opacity-60',
        className,
      )}
    >
      {value.map((tag) => (
        <span
          key={tag}
          className="inline-flex h-6 items-center gap-1 rounded-xs border border-line bg-surface-2 pr-0.5 pl-1.5 font-mono text-[0.7rem] text-fg"
        >
          {tag}
          <button
            type="button"
            disabled={disabled}
            onClick={() => onChange(value.filter((v) => v !== tag))}
            aria-label={t('common:tags.remove', { tag })}
            className="grid size-4 place-items-center rounded-[2px] text-fg-subtle hover:bg-surface-3 hover:text-fg"
          >
            <X className="size-3" aria-hidden />
          </button>
        </span>
      ))}
      <input
        id={id}
        value={draft}
        disabled={disabled || value.length >= maxTags}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={onKeyDown}
        onPaste={(e) => {
          const text = e.clipboardData.getData('text')
          if (/[\s,;]/.test(text)) {
            e.preventDefault()
            add(text)
          }
        }}
        onBlur={() => {
          if (draft.trim()) add(draft)
          onBlur?.()
        }}
        list={available.length > 0 ? listId : undefined}
        placeholder={value.length === 0 ? (placeholder ?? t('common:tags.placeholder')) : undefined}
        className="h-6 min-w-24 flex-1 bg-transparent px-1 text-sm text-fg outline-none placeholder:text-fg-faint"
        autoComplete="off"
        spellCheck={false}
        {...aria}
      />
      {available.length > 0 && listId ? (
        <datalist id={listId}>
          {available.map((s) => (
            <option key={s} value={s} />
          ))}
        </datalist>
      ) : null}
    </div>
  )
}
