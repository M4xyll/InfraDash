import { Command } from 'cmdk'
import {
  DatabaseBackup,
  Hash,
  MapPin,
  Network,
  Radar,
  Search,
  Server,
  type LucideIcon,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import { useSearch } from '@/api/hooks/useSearch'
import type { SearchResult, SearchResultType } from '@/api/types'
import { StatusDot } from '@/components/data/StatusDot'
import { Kbd } from '@/components/ui/Kbd'
import { Spinner } from '@/components/ui/Spinner'
import { cn } from '@/lib/cn'
import { useDebounce } from '@/lib/hooks/useDebounce'

import { setCommandPaletteOpen, useCommandPaletteOpen } from './commandPaletteState'
import { rankCommands } from './paletteFilter'
import { usePaletteEntries, type PaletteEntry } from './usePaletteEntries'

/** Server search kicks in from this many characters (GET /search). */
const MIN_SEARCH_LENGTH = 2

const RESULT_ICONS: Record<SearchResultType, LucideIcon> = {
  asset: Server,
  location: MapPin,
  subnet: Network,
  ip: Hash,
  backup_target: DatabaseBackup,
  monitor: Radar,
}

const itemClass =
  'group flex h-9 cursor-default items-center gap-2.5 rounded-md px-2.5 text-sm text-fg-muted select-none ' +
  'data-[selected=true]:bg-surface-2 data-[selected=true]:text-fg [&_svg]:size-4 [&_svg]:shrink-0 [&_svg]:text-fg-subtle'

const groupClass =
  '[&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pt-2.5 [&_[cmdk-group-heading]]:pb-1 ' +
  '[&_[cmdk-group-heading]]:text-2xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:text-fg-faint'

const byKeywords = (entry: PaletteEntry) => entry.keywords

/**
 * Global command palette (Cmd/Ctrl+K): server-side search, the current
 * page's commands, navigation and quick actions. Filtering is ours
 * (`rankCommands`), cmdk only provides the accessible listbox and keyboard.
 */
export function CommandPalette() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const open = useCommandPaletteOpen()
  const [query, setQuery] = useState('')
  const debounced = useDebounce(query, 200)
  const search = useSearch(open ? debounced : '')
  const entries = usePaletteEntries()

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setCommandPaletteOpen(!open)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open])

  const close = () => {
    setCommandPaletteOpen(false)
    setQuery('')
  }
  const run = (action: () => void) => {
    close()
    action()
  }

  const trimmed = query.trim()
  const searchable = trimmed.length >= MIN_SEARCH_LENGTH
  const results =
    searchable && debounced.trim().length >= MIN_SEARCH_LENGTH ? (search.data?.items ?? []) : []
  const searching = searchable && (search.isFetching || debounced.trim() !== trimmed)
  const page = rankCommands(entries.page, trimmed, byKeywords)
  const navigation = rankCommands(entries.navigation, trimmed, byKeywords)
  const actions = rankCommands(entries.actions, trimmed, byKeywords)

  let emptyText = t('layout:palette.typeToSearch')
  if (searching) emptyText = t('layout:palette.searching')
  else if (trimmed) emptyText = t('layout:palette.noResults', { query: trimmed })

  return (
    <Command.Dialog
      open={open}
      onOpenChange={(next) => (next ? setCommandPaletteOpen(true) : close())}
      label={t('layout:palette.label')}
      shouldFilter={false}
      loop
      overlayClassName="fixed inset-0 z-modal bg-overlay backdrop-blur-[2px] data-[state=open]:animate-fade-in"
      contentClassName={cn(
        'fixed top-[12vh] left-1/2 z-modal w-[calc(100vw-2rem)] max-w-xl -translate-x-1/2 overflow-hidden',
        'rounded-xl border border-line bg-surface-1 shadow-lg focus:outline-none data-[state=open]:animate-pop-in',
      )}
    >
      <div className="flex items-center gap-2.5 border-b border-line-subtle px-4">
        <Search className="size-4 shrink-0 text-fg-subtle" aria-hidden />
        <Command.Input
          value={query}
          onValueChange={setQuery}
          placeholder={t('layout:palette.placeholder')}
          className="h-12 flex-1 bg-transparent text-md text-fg outline-none placeholder:text-fg-faint"
        />
        {search.isFetching ? (
          <Spinner size={14} label={null} className="text-fg-subtle" />
        ) : (
          <Kbd>Esc</Kbd>
        )}
      </div>
      <Command.List className="max-h-[min(60vh,28rem)] overflow-y-auto p-1.5">
        <Command.Empty className="px-3 py-10 text-center text-sm text-fg-subtle">
          {emptyText}
        </Command.Empty>

        {results.length > 0 ? (
          <Command.Group heading={t('layout:palette.groups.results')} className={groupClass}>
            {results.map((r) => (
              <ResultItem
                key={`${r.type}:${r.id}`}
                result={r}
                onSelect={() => run(() => void navigate(r.url))}
              />
            ))}
          </Command.Group>
        ) : null}

        <EntryGroup heading={t('layout:palette.groups.page')} entries={page} onRun={run} />
        <EntryGroup
          heading={t('layout:palette.groups.navigation')}
          entries={navigation}
          onRun={run}
        />
        <EntryGroup heading={t('layout:palette.groups.actions')} entries={actions} onRun={run} />
      </Command.List>
      <div className="flex items-center gap-4 border-t border-line-subtle bg-surface-2/40 px-4 py-2 text-2xs text-fg-faint">
        <span className="flex items-center gap-1.5">
          <Kbd>↑</Kbd>
          <Kbd>↓</Kbd> {t('layout:palette.hints.navigate')}
        </span>
        <span className="flex items-center gap-1.5">
          <Kbd>↵</Kbd> {t('layout:palette.hints.open')}
        </span>
      </div>
    </Command.Dialog>
  )
}

function EntryGroup({
  heading,
  entries,
  onRun,
}: {
  heading: string
  entries: PaletteEntry[]
  onRun: (action: () => void) => void
}) {
  if (entries.length === 0) return null
  return (
    <Command.Group heading={heading} className={groupClass}>
      {entries.map((entry) => (
        <Command.Item
          key={entry.id}
          value={entry.id}
          onSelect={() => onRun(entry.run)}
          className={itemClass}
        >
          <entry.icon aria-hidden />
          <span className="flex-1 truncate">{entry.label}</span>
          {entry.hint ? <span className="text-2xs text-fg-faint">{entry.hint}</span> : null}
          {entry.trailingIcon ? <entry.trailingIcon aria-hidden /> : null}
          {entry.shortcut ? <Kbd>{entry.shortcut}</Kbd> : null}
        </Command.Item>
      ))}
    </Command.Group>
  )
}

function ResultItem({ result, onSelect }: { result: SearchResult; onSelect: () => void }) {
  const { t } = useTranslation()
  const Icon = RESULT_ICONS[result.type]
  return (
    <Command.Item
      value={`result:${result.type}:${result.id}`}
      onSelect={onSelect}
      className={itemClass}
    >
      <Icon aria-hidden />
      <span className="min-w-0 flex-1 truncate">
        <span className="text-fg">{result.label}</span>
        {result.sublabel ? (
          <span className="ml-2 text-xs text-fg-subtle">{result.sublabel}</span>
        ) : null}
      </span>
      {result.status ? (
        <StatusDot
          status={result.status}
          kind={result.type === 'monitor' ? 'monitor' : 'asset'}
          size="sm"
        />
      ) : null}
      <span className="text-2xs text-fg-faint">{t(`layout:palette.types.${result.type}`)}</span>
    </Command.Item>
  )
}
