import { ChevronRight, Lock } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/Badge'
import { Checkbox } from '@/components/ui/Checkbox'
import { cn } from '@/lib/cn'

import { checkState, permissionLevel, type PermissionGroup } from '../../lib/permissionMatrix'
import { usePermissionLabels } from './usePermissionLabels'

export interface PermissionGroupRowProps {
  group: PermissionGroup
  selected: ReadonlySet<string>
  /** Full access (*) is on: everything shows as granted and locked. */
  full: boolean
  grantable: ReadonlySet<string>
  readOnly: boolean
  expanded: boolean
  onExpandedChange: (expanded: boolean) => void
  onToggle: (keys: readonly string[], on: boolean) => void
}

/** One catalog group of the permission matrix (a <tbody>: summary row + details). */
export function PermissionGroupRow({
  group,
  selected,
  full,
  grantable,
  readOnly,
  expanded,
  onExpandedChange,
  onToggle,
}: PermissionGroupRowProps) {
  const { t } = useTranslation('admin')
  const { groupLabel, permissionLabel } = usePermissionLabels()
  const detailsId = useId()
  const label = groupLabel(group.id)
  const granted = full
    ? group.permissions.length
    : group.permissions.filter((p) => selected.has(p.key)).length

  const column = (keys: readonly string[], level: 'read' | 'write') => {
    if (keys.length === 0) {
      return (
        <span className="text-fg-faint">
          <span aria-hidden>{'·'}</span>
          <span className="sr-only">{t('permissions.matrix.notApplicable')}</span>
        </span>
      )
    }
    const state = full ? true : checkState(selected, keys)
    const locked = readOnly || full || keys.every((k) => !grantable.has(k))
    return (
      <Checkbox
        aria-label={t('permissions.matrix.columnLabel', {
          level: t(`permissions.level.${level}`),
          group: label,
        })}
        checked={state}
        disabled={locked}
        onCheckedChange={() => onToggle(keys, state !== true)}
      />
    )
  }

  return (
    <tbody className="border-b border-line-subtle last:border-0">
      <tr className={cn('transition-colors duration-100', expanded && 'bg-surface-2/40')}>
        <th scope="row" className="px-1.5 py-1.5 text-left font-normal">
          <button
            type="button"
            aria-expanded={expanded}
            aria-controls={detailsId}
            onClick={() => onExpandedChange(!expanded)}
            className="flex w-full items-center gap-2 rounded-sm px-1.5 py-1 text-left transition-colors hover:bg-surface-2"
          >
            <ChevronRight
              className={cn(
                'size-3.5 shrink-0 text-fg-subtle transition-transform duration-150 motion-reduce:transition-none',
                expanded && 'rotate-90',
              )}
              aria-hidden
            />
            <span className="min-w-0 flex-1 truncate font-medium text-fg">{label}</span>
            <span className="shrink-0 numeric text-2xs text-fg-subtle">
              {t('permissions.matrix.count', { granted, total: group.permissions.length })}
            </span>
          </button>
        </th>
        <td className="px-2 py-1.5 text-center align-middle">
          <span className="inline-flex">{column(group.read, 'read')}</span>
        </td>
        <td className="px-2 py-1.5 text-center align-middle">
          <span className="inline-flex">{column(group.write, 'write')}</span>
        </td>
      </tr>
      <tr id={detailsId} hidden={!expanded}>
        <td colSpan={3} className="px-3 pt-1 pb-3">
          <ul className="flex animate-fade-in flex-col gap-2.5 border-l border-line pl-4 motion-reduce:animate-none">
            {group.permissions.map((permission) => {
              const level = permissionLevel(permission.key)
              const allowed = grantable.has(permission.key)
              return (
                <li key={permission.key} className="flex items-start justify-between gap-3">
                  <Checkbox
                    checked={full || selected.has(permission.key)}
                    disabled={readOnly || full || !allowed}
                    onCheckedChange={(checked) => onToggle([permission.key], checked === true)}
                    label={permissionLabel(permission)}
                    description={
                      <span className="inline-flex items-center gap-1.5">
                        <code className="font-mono text-2xs">{permission.key}</code>
                        {!allowed && !readOnly ? (
                          <span className="inline-flex items-center gap-1 text-fg-subtle">
                            <Lock className="size-3" aria-hidden />
                            {t('permissions.matrix.notHeld')}
                          </span>
                        ) : null}
                      </span>
                    }
                  />
                  {level !== 'other' ? (
                    <Badge tone={level === 'write' ? 'accent' : 'neutral'} variant="outline">
                      {t(`permissions.level.${level}`)}
                    </Badge>
                  ) : null}
                </li>
              )
            })}
          </ul>
        </td>
      </tr>
    </tbody>
  )
}
