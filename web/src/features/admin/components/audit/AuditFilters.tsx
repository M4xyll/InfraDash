import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { ActiveFilters, type ActiveFilter } from '@/components/data/FilterChips'
import { FilterChips } from '@/components/data/FilterChips'
import { SearchInput } from '@/components/data/SearchInput'
import { Select, type SelectOption } from '@/components/ui/Select'
import { Toolbar, ToolbarGroup } from '@/components/ui/Toolbar'

import {
  AUDIT_ACTOR_TYPES,
  AUDIT_RANGES,
  AUDIT_TARGET_TYPES,
  type AuditFilterValues,
} from '../../lib/auditFilters'
import { AuditCustomRange } from './AuditCustomRange'

const ANY = 'any'

export interface AuditFiltersProps {
  values: AuditFilterValues
  setFilter: (key: keyof AuditFilterValues, value: string | null) => void
  /** Sets several filters at once (range + dates). */
  setFilters: (values: Partial<Record<keyof AuditFilterValues, string | null>>) => void
}

/** Filters of the audit log, all kept in the URL. */
export function AuditFilters({ values, setFilter, setFilters }: AuditFiltersProps) {
  const { t } = useTranslation('admin')

  const actorOptions = useMemo<SelectOption[]>(
    () => [
      { value: ANY, label: t('audit.filters.anyActor') },
      ...AUDIT_ACTOR_TYPES.map((a) => ({ value: a, label: t(`audit.actorTypes.${a}`) })),
    ],
    [t],
  )
  const targetOptions = useMemo<SelectOption[]>(() => {
    const known: string[] = [...AUDIT_TARGET_TYPES]
    if (values.target_type && !known.includes(values.target_type)) known.push(values.target_type)
    return [
      { value: ANY, label: t('audit.filters.anyTarget') },
      ...known.map((v) => ({
        value: v,
        label: t(`audit.targetTypes.${v}`, { defaultValue: v }),
      })),
    ]
  }, [t, values.target_type])
  const rangeOptions = useMemo<SelectOption[]>(
    () => [
      { value: ANY, label: t('audit.filters.allTime') },
      ...AUDIT_RANGES.map((r) => ({ value: r, label: t(`audit.filters.ranges.${r}`) })),
    ],
    [t],
  )

  const active: ActiveFilter[] = []
  if (values.actor_id) {
    active.push({
      key: 'actor_id',
      label: t('audit.filters.actorId', { id: values.actor_id }),
      onRemove: () => setFilter('actor_id', null),
    })
  }
  if (values.target_id) {
    active.push({
      key: 'target_id',
      label: t('audit.filters.targetId', { id: values.target_id }),
      onRemove: () => setFilter('target_id', null),
    })
  }

  const success = values.success === 'true' || values.success === 'false' ? values.success : null
  return (
    <div className="flex flex-col gap-1 pb-3">
      <Toolbar aria-label={t('audit.filters.label')} className="pb-0">
        <SearchInput
          value={values.action ?? ''}
          onChange={(v) => setFilter('action', v || null)}
          placeholder={t('audit.filters.action')}
          aria-label={t('audit.filters.actionLabel')}
          className="w-full sm:w-60"
        />
        <ToolbarGroup>
          <Select
            aria-label={t('audit.filters.actorType')}
            value={values.actor_type ?? ANY}
            onValueChange={(v) => setFilter('actor_type', v === ANY ? null : v)}
            options={actorOptions}
            className="w-40"
          />
          <Select
            aria-label={t('audit.filters.targetType')}
            value={values.target_type ?? ANY}
            onValueChange={(v) => setFilter('target_type', v === ANY ? null : v)}
            options={targetOptions}
            className="w-40"
          />
          <Select
            aria-label={t('audit.filters.range')}
            value={values.range ?? ANY}
            onValueChange={(v) => setFilters({ range: v === ANY ? null : v, from: null, to: null })}
            options={rangeOptions}
            className="w-40"
          />
          <FilterChips
            label={t('audit.filters.result')}
            value={success}
            onChange={(v) => setFilter('success', v)}
            options={[
              { value: 'true', label: t('audit.result.success') },
              { value: 'false', label: t('audit.result.failure') },
            ]}
          />
        </ToolbarGroup>
      </Toolbar>
      {values.range === 'custom' ? (
        <AuditCustomRange
          from={values.from}
          to={values.to}
          onChange={(from, to) => setFilters({ from, to })}
        />
      ) : null}
      <ActiveFilters
        filters={active}
        onClearAll={() => setFilters({ actor_id: null, target_id: null })}
        className="pt-1"
      />
    </div>
  )
}
