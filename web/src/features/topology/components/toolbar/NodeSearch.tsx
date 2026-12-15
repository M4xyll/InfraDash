import { ChevronDown, ChevronUp, Search, X } from 'lucide-react'
import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { IconButton } from '@/components/ui/IconButton'
import { Input } from '@/components/ui/Input'
import { cn } from '@/lib/cn'
import { formatNumber } from '@/lib/format'

import type { NodeSearch as NodeSearchState } from '../../hooks/useNodeSearch'

export interface NodeSearchProps {
  search: NodeSearchState
  /** Centres the camera on a match. */
  onFocus: (id: string) => void
  className?: string
}

/**
 * Finds nodes by name, IP, type or tag. Matches light up on the canvas;
 * Enter / Shift+Enter (or the arrows) jump from one match to the next.
 * "/" focuses the field from anywhere on the page.
 */
export function NodeSearch({ search, onFocus, className }: NodeSearchProps) {
  const { t } = useTranslation('topology')
  const inputRef = useRef<HTMLInputElement>(null)
  const { query, matches, index } = search

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null
      const typing =
        target && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName))
      if (event.key === '/' && !typing && !event.metaKey && !event.ctrlKey) {
        event.preventDefault()
        inputRef.current?.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const go = (delta: 1 | -1) => {
    const id = search.step(delta)
    if (id) onFocus(id)
  }

  const hasQuery = query.trim().length > 0
  const counter = hasQuery
    ? matches.length === 0
      ? t('search.none')
      : t('search.position', {
          current: formatNumber(index < 0 ? 0 : index + 1),
          total: formatNumber(matches.length),
        })
    : ''

  return (
    <div className={cn('relative flex min-w-0 items-center gap-1', className)}>
      <div className="relative min-w-0 flex-1">
        <Input
          ref={inputRef}
          size="sm"
          type="search"
          value={query}
          onChange={(event) => search.setQuery(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault()
              go(event.shiftKey ? -1 : 1)
            } else if (event.key === 'Escape' && query) {
              event.stopPropagation()
              search.setQuery('')
            }
          }}
          placeholder={t('search.placeholder')}
          aria-label={t('search.label')}
          aria-describedby="topology-search-count"
          prefix={<Search />}
          className="pr-20 [&::-webkit-search-cancel-button]:hidden"
          autoComplete="off"
          spellCheck={false}
        />
        <span className="pointer-events-none absolute top-1/2 right-7 -translate-y-1/2 numeric text-2xs text-fg-subtle">
          <span id="topology-search-count" aria-live="polite">
            {counter}
          </span>
        </span>
        {query ? (
          <button
            type="button"
            aria-label={t('common:actions.clear')}
            onClick={() => {
              search.setQuery('')
              inputRef.current?.focus()
            }}
            className="absolute top-1/2 right-1.5 grid size-5 -translate-y-1/2 place-items-center rounded-xs text-fg-subtle hover:bg-surface-3 hover:text-fg"
          >
            <X aria-hidden className="size-3.5" />
          </button>
        ) : (
          <kbd className="pointer-events-none absolute top-1/2 right-2 hidden h-4.5 -translate-y-1/2 items-center rounded-xs border border-line px-1 text-2xs text-fg-faint sm:inline-flex">
            /
          </kbd>
        )}
      </div>
      {matches.length > 0 ? (
        <div className="flex items-center">
          <IconButton
            size="sm"
            label={t('search.previous')}
            icon={<ChevronUp />}
            onClick={() => go(-1)}
          />
          <IconButton
            size="sm"
            label={t('search.next')}
            icon={<ChevronDown />}
            onClick={() => go(1)}
          />
        </div>
      ) : null}
    </div>
  )
}
