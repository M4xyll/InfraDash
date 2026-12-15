import { useTranslation } from 'react-i18next'

import { FilterChips } from '@/components/data/FilterChips'
import { SearchInput } from '@/components/data/SearchInput'
import { StatusDot } from '@/components/data/StatusDot'
import { Toolbar, ToolbarSpacer } from '@/components/ui/Toolbar'
import { formatNumber } from '@/lib/format'

import { CONNECTION_FILTERS, type AgentConnection } from '../lib/agentState'

export interface AgentFiltersProps {
  q: string
  onQueryChange: (q: string) => void
  connection: AgentConnection | null
  onConnectionChange: (value: AgentConnection | null) => void
  /** Matching agents, null while unknown. */
  total: number | null
}

/** Search and connection filter of the agents table (kept in the URL). */
export function AgentFilters({
  q,
  onQueryChange,
  connection,
  onConnectionChange,
  total,
}: AgentFiltersProps) {
  const { t } = useTranslation('agents')
  return (
    <Toolbar aria-label={t('filters.label')}>
      <SearchInput
        value={q}
        onChange={onQueryChange}
        placeholder={t('filters.search')}
        slashShortcut
      />
      <FilterChips
        label={t('filters.connection')}
        value={connection}
        onChange={onConnectionChange}
        options={CONNECTION_FILTERS.map((value) => ({
          value,
          label: t(`common:status.agent.${value}`),
          icon: <StatusDot kind="agent" status={value} size="sm" pulse={false} />,
        }))}
      />
      <ToolbarSpacer />
      {total !== null ? (
        <span className="numeric text-xs text-fg-subtle" aria-live="polite">
          {t('filters.count', { count: total, formatted: formatNumber(total) })}
        </span>
      ) : null}
    </Toolbar>
  )
}
