import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { Role } from '@/api/types'
import { FilterChips } from '@/components/data/FilterChips'
import { SearchInput } from '@/components/data/SearchInput'
import type { ListParamsState } from '@/components/data/useListParams'
import { Select, type SelectOption } from '@/components/ui/Select'
import { Toolbar, ToolbarGroup } from '@/components/ui/Toolbar'

const ALL = 'all'

export interface UserFiltersProps {
  list: ListParamsState<'role_id' | 'is_active'>
  roles: readonly Role[] | undefined
}

/** Search, role and state filters of the users table (kept in the URL). */
export function UserFilters({ list, roles }: UserFiltersProps) {
  const { t } = useTranslation('admin')
  const roleOptions = useMemo<SelectOption[]>(
    () => [
      { value: ALL, label: t('users.filters.allRoles') },
      ...(roles ?? []).map((r) => ({ value: r.id, label: r.name })),
    ],
    [roles, t],
  )
  const state = list.filters.is_active
  return (
    <Toolbar aria-label={t('users.filters.label')}>
      <SearchInput
        value={list.q}
        onChange={list.setQ}
        placeholder={t('users.filters.search')}
        aria-label={t('users.filters.search')}
        slashShortcut
        className="w-full sm:w-72"
      />
      <ToolbarGroup>
        <Select
          aria-label={t('users.filters.role')}
          value={list.filters.role_id ?? ALL}
          onValueChange={(v) => list.setFilter('role_id', v === ALL ? null : v)}
          options={roleOptions}
          className="w-44"
        />
        <FilterChips
          label={t('users.filters.state')}
          value={state === 'true' || state === 'false' ? state : null}
          onChange={(v) => list.setFilter('is_active', v)}
          options={[
            { value: 'true', label: t('users.state.active') },
            { value: 'false', label: t('users.state.inactive') },
          ]}
        />
      </ToolbarGroup>
    </Toolbar>
  )
}
