import { useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import { useOverview } from '@/api/hooks/useOverview'
import { usePublicSettings } from '@/api/hooks/usePublicSettings'
import { getAuthMode, subscribeAuthMode } from '@/api/session'
import { useBandwidthStream } from '@/features/dashboard/hooks/useBandwidthStream'
import { useComposition } from '@/features/dashboard/hooks/useComposition'
import { useFleetSummary } from '@/features/dashboard/hooks/useFleetSummary'
import { useLiveBandwidth } from '@/features/dashboard/hooks/useLiveBandwidth'
import {
  STREAM_WINDOW_MS,
  useLiveBandwidthSeries,
} from '@/features/dashboard/hooks/useLiveBandwidthSeries'
import { ASSET_KINDS } from '@/features/dashboard/lib/composition'
import { cn } from '@/lib/cn'
import { useDocumentTitle } from '@/lib/hooks/useDocumentTitle'
import { useInstanceName } from '@/lib/hooks/useInstanceName'
import { useFeatures } from '@/lib/hooks/useFeatures'

import { BandwidthBoard } from '../components/BandwidthBoard'
import { CapacityBars } from '../components/CapacityBars'
import { DdosAlert } from '../components/DdosAlert'
import { DdosCalm } from '../components/DdosCalm'
import { KindCounter } from '../components/KindCounter'
import { ProblemsBoard } from '../components/ProblemsBoard'
import { StatusBanner } from '../components/StatusBanner'
import { TvBackdrop } from '../components/TvBackdrop'
import { TvControls } from '../components/TvControls'
import { TvError } from '../components/TvError'
import { TvHeader } from '../components/TvHeader'
import { useForceDarkTheme } from '../hooks/useForceDarkTheme'
import { useIdle } from '../hooks/useIdle'
import { useOutageChime } from '../hooks/useOutageChime'
import { usePixelShift } from '../hooks/usePixelShift'
import { useTvConnection } from '../hooks/useTvConnection'
import { useTvScale } from '../hooks/useTvScale'

const CHART_WINDOW_MS = 15 * 60_000
const IDLE_MS = 3_000
const DEFAULT_STORAGE_WARN = 85
const DEFAULT_BANDWIDTH_WARN = 80

/**
 * Full-screen kiosk view for wall displays: read from a distance, no
 * interaction needed. Session or kiosk token (TvGate), dark only, scaled to
 * the viewport, protected against burn-in.
 */
export function TvPage() {
  const { t } = useTranslation('tv')
  useDocumentTitle(t('tv.title'))
  useForceDarkTheme()
  useTvScale()
  const [params] = useSearchParams()
  const overview = useOverview()
  const data = overview.data
  const fleet = useFleetSummary(data)
  const composition = useComposition(data)
  const { data: settings } = usePublicSettings()
  const instanceFallback = useInstanceName()
  const auth = useSyncExternalStore(subscribeAuthMode, getAuthMode, getAuthMode)

  const live = useLiveBandwidth(data)
  const samples = useBandwidthStream(STREAM_WINDOW_MS, live)
  const series = useLiveBandwidthSeries('1h', samples, CHART_WINDOW_MS)

  const idle = useIdle(IDLE_MS)
  const shift = usePixelShift()
  const sound = useOutageChime(data?.problems, params.get('sound') === '1')
  const connection = useTvConnection(overview.error)
  const { enabled } = useFeatures()
  const ddos = enabled('ddos')
  const activeAttacks = Math.max(data?.ddos.active ?? 0, data?.ddos.active_events.length ?? 0)

  return (
    <div
      className={cn(
        'relative isolate min-h-dvh overflow-x-hidden bg-bg text-fg lg:h-dvh lg:overflow-hidden',
        idle && 'cursor-none',
      )}
    >
      <TvBackdrop health={fleet?.health ?? null} />
      <div
        className="flex min-h-dvh flex-col gap-[1.25rem] p-[1.8rem] transition-transform duration-[2000ms] ease-in-out lg:h-dvh"
        style={{ transform: `translate3d(${shift.x}px, ${shift.y}px, 0)` }}
      >
        <TvHeader
          instance={data?.instance_name.trim() || instanceFallback}
          connection={connection}
          updatedAt={overview.dataUpdatedAt}
          sound={sound}
        />
        {overview.error && !data ? (
          <TvError error={overview.error} />
        ) : (
          <>
            <StatusBanner fleet={fleet} problems={data?.problems ?? []} />
            <main className="grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)] gap-[1.25rem] lg:grid-cols-[minmax(0,1.8fr)_minmax(0,1fr)]">
              <div className="flex min-h-0 flex-col gap-[1.25rem]">
                <div className="grid grid-cols-[minmax(0,1fr)] gap-[1.25rem] md:grid-cols-3">
                  {ASSET_KINDS.map((kind) => (
                    <KindCounter
                      key={kind}
                      kind={kind}
                      row={composition?.find((r) => r.kind === kind) ?? null}
                    />
                  ))}
                </div>
                <div className="flex min-h-0 flex-1 flex-col">
                  <BandwidthBoard
                    rx={live?.rx_bps}
                    tx={live?.tx_bps}
                    capacityMbps={live?.capacity_mbps}
                    warnAt={settings?.['alerts.bandwidth_warn_pct'] ?? DEFAULT_BANDWIDTH_WARN}
                    points={series.points}
                    windowMs={CHART_WINDOW_MS}
                  />
                </div>
                {data ? (
                  <CapacityBars
                    overview={data}
                    backups={enabled('backups')}
                    storageWarn={settings?.['alerts.storage_warn_pct'] ?? DEFAULT_STORAGE_WARN}
                  />
                ) : null}
              </div>
              <div className="flex min-w-0 flex-col gap-[1.25rem] lg:min-h-0">
                {!ddos ? null : data && activeAttacks > 0 ? (
                  <DdosAlert active={activeAttacks} events={data.ddos.active_events} />
                ) : data ? (
                  <DdosCalm last24h={data.ddos.last_24h} />
                ) : null}
                {/* Stacked layouts scroll: give the board room for a few rows. */}
                <ProblemsBoard
                  problems={data?.problems}
                  health={fleet?.health ?? null}
                  className="min-h-[34rem] flex-1 lg:min-h-0"
                />
              </div>
            </main>
          </>
        )}
      </div>
      <TvControls visible={!idle} canExit={auth.kind === 'session'} />
    </div>
  )
}
