import { ChevronLeft, ChevronRight, CornerDownLeft } from 'lucide-react'
import { useId, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { IconButton } from '@/components/ui/IconButton'
import { Input } from '@/components/ui/Input'
import { Select } from '@/components/ui/Select'
import { formatNumber } from '@/lib/format'

import type { CidrInfo } from '../../lib/cidr'
import { pageRange } from '../../lib/gridPaging'

/** Above this many /24 blocks, a dropdown is no longer usable: jump by address instead. */
const MAX_SELECT_PAGES = 256

export interface GridPagerProps {
  info: CidrInfo
  page: number
  pageCount: number
  onPageChange: (page: number) => void
  /** Moves to the block holding `address`; false when it is outside the subnet. */
  onJump: (address: string) => boolean
  /** Warms the cache of a neighbouring block. */
  onPrefetch?: (page: number) => void
}

/** Block selector of the grid: previous/next, block list and "go to address". */
export function GridPager({
  info,
  page,
  pageCount,
  onPageChange,
  onJump,
  onPrefetch,
}: GridPagerProps) {
  const { t } = useTranslation('ipam')
  const jumpId = useId()
  const [jump, setJump] = useState('')
  const [jumpError, setJumpError] = useState(false)
  const range = pageRange(info, page)

  const options = useMemo(() => {
    if (pageCount > MAX_SELECT_PAGES) return null
    return Array.from({ length: pageCount }, (_, p) => {
      const r = pageRange(info, p)
      return { value: String(p), label: r.cidr ?? `${r.first} – ${r.last}`, textValue: r.first }
    })
  }, [info, pageCount])

  if (pageCount <= 1) return null

  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
      <div className="flex items-center gap-1">
        <IconButton
          label={t('grid.prev')}
          icon={<ChevronLeft />}
          size="sm"
          variant="secondary"
          disabled={page <= 0}
          onClick={() => onPageChange(page - 1)}
          onPointerEnter={() => page > 0 && onPrefetch?.(page - 1)}
        />
        {options ? (
          <Select
            value={String(page)}
            onValueChange={(v) => onPageChange(Number(v))}
            options={options}
            size="sm"
            className="w-48 font-mono text-[0.78rem]"
            aria-label={t('grid.block')}
          />
        ) : (
          <span className="px-2 font-mono text-[0.78rem] text-fg">{range.cidr ?? range.first}</span>
        )}
        <IconButton
          label={t('grid.next')}
          icon={<ChevronRight />}
          size="sm"
          variant="secondary"
          disabled={page >= pageCount - 1}
          onClick={() => onPageChange(page + 1)}
          onPointerEnter={() => page < pageCount - 1 && onPrefetch?.(page + 1)}
        />
        <span className="ml-1 numeric text-xs text-fg-subtle">
          {t('grid.blockOf', { page: formatNumber(page + 1), count: formatNumber(pageCount) })}
        </span>
      </div>
      <form
        className="flex items-center gap-1.5"
        onSubmit={(e) => {
          e.preventDefault()
          const ok = jump.trim() !== '' && onJump(jump.trim())
          setJumpError(!ok)
          if (ok) setJump('')
        }}
      >
        <label htmlFor={jumpId} className="text-xs text-fg-subtle">
          {t('grid.jump')}
        </label>
        <Input
          id={jumpId}
          size="sm"
          mono
          value={jump}
          onChange={(e) => {
            setJump(e.target.value)
            setJumpError(false)
          }}
          placeholder={range.first}
          aria-invalid={jumpError || undefined}
          aria-describedby={jumpError ? `${jumpId}-error` : undefined}
          autoComplete="off"
          spellCheck={false}
          className="w-36"
          suffix={<CornerDownLeft aria-hidden className="size-3.5!" />}
        />
        {jumpError ? (
          <span id={`${jumpId}-error`} role="alert" className="text-xs text-down">
            {t('grid.jumpInvalid')}
          </span>
        ) : null}
      </form>
    </div>
  )
}
