import { useQueryClient } from '@tanstack/react-query'
import { Keyboard } from 'lucide-react'
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import type { IPAddress, IPStatus, Subnet, SubnetSlot } from '@/api/types'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'
import { Switch } from '@/components/ui/Switch'

import { prefetchSubnetSlots, useSubnetSlots } from '../../api'
import type { CidrInfo } from '../../lib/cidr'
import {
  clampPage,
  gridColumns,
  gridPageCount,
  indexInPage,
  pageForAddress,
  pageRange,
  pageSlotCount,
} from '../../lib/gridPaging'
import { AddressEditor, type AddressEditorTarget } from '../AddressEditor'
import { ReleaseAddressDialog } from '../ReleaseAddressDialog'
import { GridLegend } from './GridLegend'
import { GridPager } from './GridPager'
import { IpGrid } from './IpGrid'
import { SlotDetails } from './SlotDetails'
import { SlotListView } from './SlotListView'
import { ViewToggle, type AddressMapView } from './ViewToggle'

export interface SubnetAddressMapProps {
  subnet: Subnet
  info: CidrInfo
  canWrite: boolean
  /**
   * Address to select after an allocation (`nonce` re-triggers it). The page
   * has already moved the `page` URL parameter to its block.
   */
  reveal: { address: string; nonce: number } | null
}

/** IPv4 address map: block pager, grid or list view, details and editors. */
export function SubnetAddressMap({ subnet, info, canWrite, reveal }: SubnetAddressMapProps) {
  const { t } = useTranslation('ipam')
  const queryClient = useQueryClient()
  const [params, setParams] = useSearchParams()
  const pageCount = gridPageCount(info.size)
  const page = clampPage(Number(params.get('page') ?? '1') - 1, pageCount)
  const view: AddressMapView = params.get('view') === 'list' ? 'list' : 'grid'
  const [hideFree, setHideFree] = useState(false)
  const [active, setActive] = useState(0)

  const setParam = useCallback(
    (key: string, value: string | null) =>
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          if (value === null) next.delete(key)
          else next.set(key, value)
          return next
        },
        { replace: true },
      ),
    [setParams],
  )
  const goToPage = useCallback(
    (next: number, activeIndex = 0) => {
      setParam('page', next === 0 ? null : String(next + 1))
      setActive(activeIndex)
    },
    [setParam],
  )

  // Select a freshly allocated address (the page already switched it into view).
  const [revealed, setRevealed] = useState<number | null>(null)
  if (reveal && reveal.nonce !== revealed) {
    setRevealed(reveal.nonce)
    const index = indexInPage(info, reveal.address)
    if (index !== null) setActive(index)
  }

  const slots = useSubnetSlots(subnet.id, page)
  const items = slots.data?.items
  const stale = slots.isPlaceholderData
  const range = pageRange(info, page)
  const columns = gridColumns(pageSlotCount(info.size, page))
  const activeSlot = items?.[active] ?? null

  const [editor, setEditor] = useState<{ open: boolean; target: AddressEditorTarget }>({
    open: false,
    target: { mode: 'create' },
  })
  const [releasing, setReleasing] = useState<{ open: boolean; ip: IPAddress | null }>({
    open: false,
    ip: null,
  })

  const assign = useCallback(
    (slot: SubnetSlot, status: IPStatus) =>
      setEditor({
        open: true,
        target: {
          mode: 'create',
          address: slot.address,
          status,
          lockAddress: true,
          // A "not ours" slot goes through the explicit override flow.
          overrideOwned: slot.status === 'not_ours',
        },
      }),
    [setEditor],
  )
  const edit = useCallback(
    (slot: SubnetSlot) => {
      if (slot.ip) setEditor({ open: true, target: { mode: 'edit', ip: slot.ip } })
    },
    [setEditor],
  )
  const activate = useCallback(
    (slot: SubnetSlot) => {
      if (!canWrite || slot.status === 'network' || slot.status === 'broadcast') return
      if (slot.ip) edit(slot)
      else assign(slot, 'assigned')
    },
    [canWrite, edit, assign],
  )
  const label = t('grid.label', { first: range.first, last: range.last })

  return (
    <section aria-labelledby="ipam-map-title" className="panel">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-line-subtle px-4 py-3">
        <div className="min-w-0">
          <h2 id="ipam-map-title" className="text-md font-semibold text-fg">
            {t('grid.title')}
          </h2>
          <p className="font-mono text-[0.75rem] text-fg-subtle">
            {range.cidr ?? `${range.first} – ${range.last}`}
          </p>
        </div>
        <ViewToggle value={view} onChange={(v) => setParam('view', v === 'list' ? 'list' : null)} />
      </header>
      {pageCount > 1 ? (
        <div className="border-b border-line-subtle px-4 py-2.5">
          <GridPager
            info={info}
            page={page}
            pageCount={pageCount}
            onPageChange={(p) => goToPage(p)}
            onPrefetch={(p) => prefetchSubnetSlots(queryClient, subnet.id, p)}
            onJump={(address) => {
              const target = pageForAddress(info, address)
              const index = indexInPage(info, address)
              if (target === null || index === null) return false
              goToPage(target, index)
              return true
            }}
          />
        </div>
      ) : null}

      {slots.error && !items ? (
        <ErrorState error={slots.error} onRetry={() => void slots.refetch()} size="compact" />
      ) : view === 'grid' ? (
        <div className="grid gap-6 p-4 lg:grid-cols-[minmax(0,42rem)_minmax(15rem,1fr)] lg:p-5">
          <div className="flex min-w-0 flex-col gap-4">
            {items ? (
              <IpGrid
                slots={items}
                columns={columns}
                label={label}
                activeIndex={active}
                onActiveChange={setActive}
                onActivate={activate}
                stale={stale}
              />
            ) : (
              <Skeleton className="aspect-square w-full max-w-[42rem] rounded-md" />
            )}
            {items ? <GridLegend slots={items} /> : null}
            <p className="flex items-center gap-1.5 text-xs text-fg-subtle max-sm:hidden">
              <Keyboard aria-hidden className="size-3.5" />
              {canWrite ? t('grid.hint') : t('grid.hintReadOnly')}
            </p>
          </div>
          <aside
            aria-label={t('grid.details.title')}
            className="h-fit rounded-lg border border-line-subtle bg-surface-2/50 p-4 lg:sticky lg:top-20"
          >
            <h3 className="mb-3 text-xs font-medium text-fg-subtle">{t('grid.details.title')}</h3>
            <SlotDetails
              slot={activeSlot}
              canWrite={canWrite}
              onAssign={assign}
              onEdit={edit}
              onRelease={(slot) => slot.ip && setReleasing({ open: true, ip: slot.ip })}
            />
          </aside>
        </div>
      ) : (
        <div className="flex flex-col gap-3 p-4">
          <Switch
            size="sm"
            checked={hideFree}
            onCheckedChange={setHideFree}
            label={t('grid.hideFree')}
            className="self-start"
          />
          <SlotListView
            caption={label}
            slots={items}
            loading={slots.isFetching}
            error={slots.error}
            onRetry={() => void slots.refetch()}
            hideFree={hideFree}
            canWrite={canWrite}
            onActivate={activate}
          />
        </div>
      )}

      <AddressEditor
        variant="dialog"
        open={editor.open}
        onOpenChange={(open) => setEditor((e) => ({ ...e, open }))}
        target={editor.target}
      />
      <ReleaseAddressDialog
        ip={releasing.ip}
        open={releasing.open}
        onOpenChange={(open) => setReleasing((r) => ({ ...r, open }))}
      />
    </section>
  )
}
