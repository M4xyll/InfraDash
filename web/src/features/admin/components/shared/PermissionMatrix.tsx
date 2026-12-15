import { Infinity as InfinityIcon } from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Permission } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { Switch } from '@/components/ui/Switch'
import { cn } from '@/lib/cn'
import { PERMISSIONS } from '@/lib/permissions'

import { groupPermissions, normalizeSelection, togglePermissions } from '../../lib/permissionMatrix'
import { PermissionGroupRow } from './PermissionGroupRow'

export interface PermissionMatrixProps {
  catalog: readonly Permission[]
  value: readonly string[]
  /** Omit for a read-only matrix (system roles, insufficient rights). */
  onChange?: (next: string[]) => void
  /** Keys the caller may grant (their own permissions); others are locked. */
  grantable: ReadonlySet<string>
  /** The caller holds "*" and may grant full access. */
  canGrantAll: boolean
  /** Shows the "Full access" switch (default true). */
  allowFullAccess?: boolean
  className?: string
}

/**
 * Permission editor: one row per catalog group with read and write columns,
 * expandable to individual permissions, and a "full access" (*) switch.
 * Granting write implies read; permissions the caller lacks are locked.
 */
export function PermissionMatrix({
  catalog,
  value,
  onChange,
  grantable,
  canGrantAll,
  allowFullAccess = true,
  className,
}: PermissionMatrixProps) {
  const { t } = useTranslation('admin')
  const groups = useMemo(() => groupPermissions(catalog), [catalog])
  const selected = useMemo(() => new Set(value), [value])
  const full = selected.has(PERMISSIONS.all)
  const readOnly = !onChange
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(() => new Set())
  // Switching full access off restores what was ticked before it was switched on.
  const beforeFull = useRef<string[]>([])

  const emit = (next: Set<string>) => onChange?.(normalizeSelection(next, catalog))

  const toggle = (keys: readonly string[], on: boolean) => {
    const usable = keys.filter((k) => grantable.has(k))
    if (usable.length === 0) return
    emit(togglePermissions(selected, usable, on, grantable))
  }

  const setFull = (on: boolean) => {
    if (on) {
      beforeFull.current = [...value]
      onChange?.([PERMISSIONS.all])
    } else {
      onChange?.(beforeFull.current.filter((k) => k !== PERMISSIONS.all))
    }
  }

  const allRead = groups.flatMap((g) => g.read)
  const locked = readOnly || full

  return (
    <div className={cn('flex flex-col gap-3', className)}>
      {allowFullAccess ? (
        <div
          className={cn(
            'rounded-lg border px-3.5 py-3 transition-colors duration-150',
            full ? 'border-accent-line bg-accent-soft' : 'border-line bg-surface-2/40',
          )}
        >
          <Switch
            checked={full}
            onCheckedChange={setFull}
            disabled={readOnly || !canGrantAll}
            label={
              <span className="inline-flex items-center gap-1.5 font-medium">
                <InfinityIcon className="size-4 text-accent-ink" aria-hidden />
                {t('permissions.full.label')}
              </span>
            }
            description={
              canGrantAll || readOnly
                ? t('permissions.full.description')
                : t('permissions.full.notAllowed')
            }
          />
        </div>
      ) : null}

      {!locked ? (
        <div className="flex flex-wrap items-center justify-end gap-1">
          <Button size="xs" variant="ghost" onClick={() => toggle(allRead, true)}>
            {t('permissions.matrix.allRead')}
          </Button>
          <Button
            size="xs"
            variant="ghost"
            onClick={() => emit(new Set([...selected].filter((k) => !grantable.has(k))))}
            disabled={selected.size === 0}
          >
            {t('permissions.matrix.clear')}
          </Button>
        </div>
      ) : null}

      <div className={cn('overflow-hidden rounded-lg border border-line', full && 'opacity-70')}>
        <table className="w-full border-collapse text-sm">
          <caption className="sr-only">{t('permissions.matrix.caption')}</caption>
          <thead>
            <tr className="border-b border-line bg-surface-2/70 text-xs text-fg-subtle">
              <th scope="col" className="h-9 px-3 text-left font-medium">
                {t('permissions.matrix.area')}
              </th>
              <th scope="col" className="h-9 w-20 px-2 text-center font-medium">
                {t('permissions.level.read')}
              </th>
              <th scope="col" className="h-9 w-20 px-2 text-center font-medium">
                {t('permissions.level.write')}
              </th>
            </tr>
          </thead>
          {groups.map((group) => (
            <PermissionGroupRow
              key={group.id}
              group={group}
              selected={selected}
              full={full}
              grantable={grantable}
              readOnly={readOnly}
              expanded={expanded.has(group.id)}
              onExpandedChange={(open) =>
                setExpanded((prev) => {
                  const next = new Set(prev)
                  if (open) next.add(group.id)
                  else next.delete(group.id)
                  return next
                })
              }
              onToggle={toggle}
            />
          ))}
        </table>
      </div>
    </div>
  )
}
