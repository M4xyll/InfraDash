import { useReactFlow } from '@xyflow/react'
import { useCallback, useEffect, useEffectEvent, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import type { SaveTopologyLayoutRequest, TopologyLayout } from '@/api/types'
import { notify } from '@/components/ui/toast'

import { useCreateLayout, useDeleteLayout, useTopologyLayouts, useUpdateLayout } from '../api'
import { persistableCollapsed } from '../lib/collapse'
import { AUTOSAVE_DELAY_MS, MAX_SAVED_POSITIONS } from '../lib/constants'
import { positionsFromRecord, positionsToRecord } from '../lib/layoutMerge'
import { parseLayoutOptions, serializeLayoutOptions } from '../lib/layoutOptions'
import type { LayoutDirection, TopoFlowEdge, TopoFlowNode } from '../lib/types'
import { selectDirty, selectRevision } from '../state/selectors'
import { useTopologyStore } from '../state/storeContext'
import type { Arrangement, TopologyStore } from '../state/topologyStore'

/** `?layout=auto` selects the automatic arrangement even when a default exists. */
export const AUTO_LAYOUT = 'auto'

const EMPTY: TopologyLayout[] = []

export interface LayoutManager {
  layouts: TopologyLayout[]
  /** False until the layout list has loaded (or failed). */
  ready: boolean
  loadError: unknown
  active: TopologyLayout | null
  select: (id: string | null) => void
  /** Saves the current arrangement into the active layout. */
  save: () => Promise<void>
  /** Saves the current arrangement as a new layout and selects it. */
  saveAs: (name: string, isDefault: boolean) => Promise<TopologyLayout>
  rename: (layout: TopologyLayout, name: string) => Promise<void>
  setDefault: (layout: TopologyLayout) => Promise<void>
  remove: (layout: TopologyLayout) => Promise<void>
  saving: boolean
  /** Epoch ms of the last successful save in this session. */
  savedAt: number | null
}

/** Arrangement stored in a layout (direction falls back to the preference). */
export function arrangementOf(
  layout: TopologyLayout | null,
  fallback: LayoutDirection,
): Arrangement {
  if (!layout) return { positions: new Map(), direction: fallback, collapsed: [], viewport: null }
  const options = parseLayoutOptions(layout.options)
  const viewport = layout.viewport
  const validViewport =
    viewport && [viewport.x, viewport.y, viewport.zoom].every(Number.isFinite) && viewport.zoom > 0
  return {
    positions: positionsFromRecord(layout.positions ?? {}),
    direction: options.direction ?? fallback,
    collapsed: options.collapsed ?? [],
    viewport: validViewport ? viewport : null,
  }
}

/**
 * Named layouts: selection (kept in `?layout=`), loading into the store,
 * explicit save, debounced autosave and layout CRUD.
 */
export function useLayoutManager(
  store: TopologyStore,
  options: { canWrite: boolean; autosave: boolean; direction: LayoutDirection },
): LayoutManager {
  const { canWrite, autosave, direction } = options
  const { t } = useTranslation('topology')
  const rf = useReactFlow<TopoFlowNode, TopoFlowEdge>()
  const [searchParams, setSearchParams] = useSearchParams()
  const query = useTopologyLayouts()
  const create = useCreateLayout()
  const update = useUpdateLayout()
  const del = useDeleteLayout()
  const [savedAt, setSavedAt] = useState<number | null>(null)
  const loadedId = useRef<string | null | undefined>(undefined)

  const ready = query.isSuccess || query.isError
  const layouts = query.data ?? EMPTY
  const param = searchParams.get('layout')
  const activeId = useMemo(() => {
    if (!ready) return undefined
    if (param === AUTO_LAYOUT) return null
    if (param && layouts.some((l) => l.id === param)) return param
    return layouts.find((l) => l.is_default)?.id ?? null
  }, [layouts, param, ready])
  const active = layouts.find((l) => l.id === activeId) ?? null

  const select = useCallback(
    (id: string | null) => {
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          next.set('layout', id ?? AUTO_LAYOUT)
          return next
        },
        { replace: true },
      )
    },
    [setSearchParams],
  )

  const load = useEffectEvent((id: string | null) => {
    const layout = layouts.find((l) => l.id === id) ?? null
    store.loadArrangement(arrangementOf(layout, direction))
  })
  useEffect(() => {
    if (activeId === undefined || loadedId.current === activeId) return
    loadedId.current = activeId
    load(activeId)
  }, [activeId])

  const body = useCallback(
    (name: string, isDefault: boolean): SaveTopologyLayoutRequest => {
      const s = store.getState()
      return {
        name,
        is_default: isDefault,
        positions: positionsToRecord(s.positions, s.subset?.order ?? [], MAX_SAVED_POSITIONS),
        viewport: rf.getViewport(),
        options: serializeLayoutOptions({
          direction: s.direction,
          collapsed: persistableCollapsed(s.model, s.collapsed),
        }),
      }
    },
    [rf, store],
  )

  const saveActive = useCallback(
    async (silent: boolean) => {
      if (!active || !canWrite) return
      const revision = store.getState().revision
      await update.mutateAsync({
        id: active.id,
        body: body(active.name, active.is_default),
        silent,
      })
      store.markSaved(revision)
      setSavedAt(Date.now())
    },
    [active, body, canWrite, store, update],
  )

  const save = useCallback(async () => {
    try {
      await saveActive(false)
      notify.success(t('layouts.toast.saved'))
    } catch (error) {
      notify.error(error, t('layouts.toast.saveFailed'))
    }
  }, [saveActive, t])

  const saveAs = useCallback(
    async (name: string, isDefault: boolean) => {
      const revision = store.getState().revision
      const layout = await create.mutateAsync(body(name, isDefault))
      // The new layout IS the current arrangement: select it without reloading.
      loadedId.current = layout.id
      store.markSaved(revision)
      setSavedAt(Date.now())
      select(layout.id)
      return layout
    },
    [body, create, select, store],
  )

  const replaceMeta = useCallback(
    (layout: TopologyLayout, patch: { name?: string; is_default?: boolean }) =>
      update.mutateAsync({
        id: layout.id,
        body: {
          name: patch.name ?? layout.name,
          is_default: patch.is_default ?? layout.is_default,
          positions: layout.positions,
          viewport: layout.viewport,
          options: layout.options,
        },
      }),
    [update],
  )

  const rename = useCallback(
    async (layout: TopologyLayout, name: string) => {
      await replaceMeta(layout, { name })
    },
    [replaceMeta],
  )

  const setDefault = useCallback(
    async (layout: TopologyLayout) => {
      try {
        await replaceMeta(layout, { is_default: true })
        notify.success(t('layouts.toast.defaultSet', { name: layout.name }))
      } catch (error) {
        notify.error(error)
      }
    },
    [replaceMeta, t],
  )

  const remove = useCallback(
    async (layout: TopologyLayout) => {
      await del.mutateAsync(layout.id)
      notify.success(t('layouts.toast.deleted', { name: layout.name }))
      if (layout.id === activeId) {
        // Keep what is on screen; it simply is not saved anywhere any more.
        loadedId.current = null
        select(null)
      }
    },
    [activeId, del, select, t],
  )

  // Debounced autosave of the active layout after each arrangement change.
  const revision = useTopologyStore(selectRevision)
  const dirty = useTopologyStore(selectDirty)
  const autosaveNow = useEffectEvent(() => {
    saveActive(true).catch((error: unknown) =>
      notify.error(error, t('layouts.toast.autosaveFailed')),
    )
  })
  const canAutosave = autosave && canWrite && active !== null
  useEffect(() => {
    if (!canAutosave || !dirty) return
    const timer = window.setTimeout(autosaveNow, AUTOSAVE_DELAY_MS)
    return () => window.clearTimeout(timer)
  }, [canAutosave, dirty, revision])

  // Unsaved manual changes: let the browser ask before closing the tab.
  const warnOnLeave = canWrite && dirty && !canAutosave
  useEffect(() => {
    if (!warnOnLeave) return
    const onBeforeUnload = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [warnOnLeave])

  return {
    layouts,
    ready,
    loadError: query.error,
    active,
    select,
    save,
    saveAs,
    rename,
    setDefault,
    remove,
    saving: update.isPending || create.isPending,
    savedAt,
  }
}
