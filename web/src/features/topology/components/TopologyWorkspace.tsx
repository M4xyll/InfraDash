import { useReactFlow } from '@xyflow/react'
import { Scan, Sparkles } from 'lucide-react'
import { useEffect, useMemo, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import { useRegisterCommands, type PaletteCommand } from '@/components/layout/commandRegistry'
import { ErrorState } from '@/components/ui/ErrorState'
import { notify } from '@/components/ui/toast'
import { cn } from '@/lib/cn'
import { useMediaQuery } from '@/lib/hooks/useMediaQuery'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useLocationOptions, useTopologyGraph } from '../api'
import { FIT_PADDING, useAutoLayout } from '../hooks/useAutoLayout'
import { useFocusNode } from '../hooks/useFocusNode'
import { useFullscreen } from '../hooks/useFullscreen'
import { useLayoutManager } from '../hooks/useLayoutManager'
import { useLiveMetricsFeed } from '../hooks/useLiveSample'
import { useNodeSearch } from '../hooks/useNodeSearch'
import { useRealtimeTopology } from '../hooks/useRealtimeTopology'
import { useTopologyPrefs } from '../hooks/useTopologyPrefs'
import { includeParam } from '../lib/viewPrefs'
import type { LayoutDirection } from '../lib/types'
import { selectDirection } from '../state/selectors'
import { useTopologyStore } from '../state/storeContext'
import type { TopologyStore } from '../state/topologyStore'
import { CanvasArea } from './canvas/CanvasArea'
import { CanvasSkeleton } from './CanvasSkeleton'
import { TopologyEmpty } from './TopologyEmpty'
import { TopologyToolbar } from './toolbar/TopologyToolbar'

/** Node types that make a graph worth drawing (internet/locations alone are not). */
const CONTENT_TYPES = new Set(['server', 'vm', 'container', 'backup_target', 'storage_pool'])

/**
 * Orchestrates the topology page: graph query → store, saved layouts,
 * realtime patches, ELK, search and the toolbar/canvas pair.
 */
export function TopologyWorkspace({ store }: { store: TopologyStore }) {
  const { t } = useTranslation('topology')
  const rf = useReactFlow()
  const [prefs, setPrefs] = useTopologyPrefs()
  const [searchParams, setSearchParams] = useSearchParams()
  const locationId = searchParams.get('location')
  const canWrite = usePermission(PERMISSIONS.topologyWrite)
  const canReadAssets = usePermission(PERMISSIONS.assetsRead)
  const reducedMotion = useMediaQuery('(prefers-reduced-motion: reduce)')

  const params = useMemo(
    () => ({
      include: includeParam(prefs.include) || undefined,
      location_id: locationId ?? undefined,
    }),
    [prefs.include, locationId],
  )
  const graph = useTopologyGraph(params)
  const data = graph.data
  const manager = useLayoutManager(store, {
    canWrite,
    autosave: prefs.autosave,
    direction: prefs.direction,
  })
  const autoLayout = useAutoLayout(store, !reducedMotion)
  const focusNode = useFocusNode(store)
  const search = useNodeSearch(store)
  const direction = useTopologyStore(selectDirection)
  const fullscreen = useFullscreen()
  useRealtimeTopology(store)
  useLiveMetricsFeed()

  // The saved layout must be known first, or the automatic arrangement would flash.
  useEffect(() => {
    if (data && manager.ready) store.setGraph(data)
  }, [manager.ready, data, store])

  // A different location is a different map: frame it once it arrives.
  const shownLocation = useRef<string | null | undefined>(undefined)
  useEffect(() => {
    if (!data || graph.isPlaceholderData) return
    if (shownLocation.current !== undefined && shownLocation.current !== locationId) {
      store.requestFit()
    }
    shownLocation.current = locationId
  }, [graph.isPlaceholderData, locationId, data, store])

  useEffect(() => {
    if (manager.loadError) notify.error(manager.loadError, t('layouts.toast.loadFailed'))
  }, [manager.loadError, t])

  const locationsQuery = useLocationOptions(canReadAssets)
  const locations = useMemo(() => {
    if (locationsQuery.data) return locationsQuery.data.map((l) => ({ id: l.id, name: l.name }))
    return (data?.nodes ?? [])
      .filter((n) => n.type === 'location' && n.ref_id)
      .map((n) => ({ id: n.ref_id ?? '', name: n.label }))
  }, [locationsQuery.data, data])

  const setLocation = (id: string | null) =>
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (id) next.set('location', id)
        else next.delete('location')
        return next
      },
      { replace: true },
    )

  const changeDirection = (next: LayoutDirection) => {
    setPrefs({ direction: next })
    store.setDirection(next)
  }

  const isEmpty = data ? !data.nodes.some((n) => CONTENT_TYPES.has(n.type)) : false
  const canvasReady = Boolean(data) && manager.ready && !isEmpty

  const { arrange } = autoLayout
  const commands = useMemo<PaletteCommand[]>(
    () => [
      {
        id: 'topology.arrange',
        label: t('toolbar.arrange'),
        icon: Sparkles,
        onSelect: () => void arrange(),
      },
      {
        id: 'topology.fit',
        label: t('zoom.fit'),
        icon: Scan,
        onSelect: () => void rf.fitView({ padding: FIT_PADDING, duration: 300 }),
      },
    ],
    [arrange, rf, t],
  )
  useRegisterCommands(commands)

  let body
  if (!data && graph.isError) {
    body = (
      <ErrorState
        error={graph.error}
        onRetry={() => void graph.refetch()}
        retrying={graph.isFetching}
        className="size-full"
      />
    )
  } else if (!data || !manager.ready) {
    body = <CanvasSkeleton />
  } else if (isEmpty) {
    body = <TopologyEmpty filtered={locationId !== null} onClearFilter={() => setLocation(null)} />
  } else {
    body = (
      <CanvasArea
        store={store}
        snapToGrid={prefs.snapToGrid}
        onSnapChange={(value) => setPrefs({ snapToGrid: value })}
        minimap={prefs.minimap}
        onMinimapChange={(value) => setPrefs({ minimap: value })}
        onDragStart={autoLayout.finishAnimation}
        onFocusNode={focusNode}
      />
    )
  }

  return (
    <div
      className={cn(
        'flex flex-1 flex-col bg-bg',
        // Fullscreen covers the whole document: pin the map over the app shell.
        fullscreen.active ? 'fixed inset-0 z-overlay' : 'relative min-h-[28rem]',
      )}
    >
      <TopologyToolbar
        manager={manager}
        canWrite={canWrite}
        autosave={prefs.autosave}
        onAutosaveChange={(value) => setPrefs({ autosave: value })}
        search={search}
        onFocusNode={focusNode}
        include={prefs.include}
        onIncludeChange={(key, value) => setPrefs({ include: { ...prefs.include, [key]: value } })}
        locations={locations}
        locationId={locationId}
        onLocationChange={setLocation}
        direction={direction}
        onDirectionChange={changeDirection}
        onArrange={() => void arrange()}
        canvasReady={canvasReady}
        fullscreen={fullscreen}
      />
      <div className="relative min-h-0 flex-1">{body}</div>
    </div>
  )
}
