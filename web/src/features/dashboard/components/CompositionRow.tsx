import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { AssetIcon } from '@/components/data/AssetIcon'
import { StatusDot } from '@/components/data/StatusDot'
import { Tooltip } from '@/components/ui/Tooltip'
import { formatNumber } from '@/lib/format'

import type { KindComposition } from '../lib/composition'
import { statusSegments } from '../lib/statusSegments'
import { StatusStackBar } from './StatusStackBar'

const KIND_PATHS = { server: '/servers', vm: '/vms', container: '/containers' } as const

/** One asset kind: up out of total, its status bar and the non-zero counts. */
export function CompositionRow({ row, linkable }: { row: KindComposition; linkable: boolean }) {
  const { t } = useTranslation('dashboard')
  const label = t(`composition.kinds.${row.kind}`)
  const segments = statusSegments(row.counts)
  const upText = t('composition.up', {
    up: formatNumber(row.counts.up),
    total: formatNumber(row.total),
  })

  return (
    <li className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-3">
        <span className="flex min-w-0 items-center gap-2.5">
          <AssetIcon kind={row.kind} variant="tile" size="sm" />
          {linkable ? (
            <Link
              to={KIND_PATHS[row.kind]}
              className="truncate rounded-xs text-sm font-medium text-fg transition-colors hover:text-accent-ink"
            >
              {label}
            </Link>
          ) : (
            <span className="truncate text-sm font-medium text-fg">{label}</span>
          )}
        </span>
        {row.exact ? (
          <span className="shrink-0 numeric text-sm text-fg-muted">{upText}</span>
        ) : (
          <Tooltip content={t('composition.estimated')}>
            <button
              type="button"
              aria-label={`${upText}. ${t('composition.estimated')}`}
              className="shrink-0 cursor-help rounded-xs numeric text-sm text-fg-muted underline decoration-line-strong decoration-dotted underline-offset-4"
            >
              ≈ {upText}
            </button>
          </Tooltip>
        )}
      </div>
      {row.total > 0 ? (
        <>
          <StatusStackBar counts={row.counts} size="md" label={label} />
          <ul className="flex flex-wrap gap-x-3 gap-y-1 text-2xs text-fg-subtle" aria-hidden>
            {segments.map((s) => (
              <li key={s.status} className="flex items-center gap-1.5">
                <StatusDot status={s.status} size="sm" pulse={false} />
                <span className="numeric font-medium text-fg-muted">{formatNumber(s.count)}</span>
                {t(`common:status.asset.${s.status}`)}
              </li>
            ))}
          </ul>
        </>
      ) : (
        <p className="text-2xs text-fg-faint">{t('composition.none')}</p>
      )}
    </li>
  )
}
