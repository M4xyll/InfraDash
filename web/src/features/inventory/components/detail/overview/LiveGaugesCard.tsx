import { Activity, Bot } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { Gauge } from '@/components/data/Gauge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Bitrate, Bytes } from '@/components/data/Units'
import { Button } from '@/components/ui/Button'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { EmptyState } from '@/components/ui/EmptyState'
import { EMPTY_VALUE, formatDuration, formatNumber } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import { useAssetLive } from '../../../hooks/useAssetLive'
import { diskPct, memoryPct, secondsSince } from '../../../lib/format'
import { InlineStat } from '../../shared/InlineStat'

/** Live CPU / memory / disk gauges, load, traffic and time in the current status. */
export function LiveGaugesCard({
  asset,
  onInstallAgent,
}: {
  asset: Pick<Asset, 'id' | 'live' | 'status' | 'status_changed_at' | 'cpu_cores'>
  /** Offered when there is no live data and the user may enroll an agent. */
  onInstallAgent?: () => void
}) {
  const { t } = useTranslation('inventory')
  const live = useAssetLive(asset)
  const now = useNow(60_000)
  const inStatus = secondsSince(asset.status_changed_at, now)

  return (
    <Card>
      <CardHeader
        icon={<Activity />}
        title={t('overview.live.title')}
        actions={
          live ? (
            <span className="text-xs text-fg-subtle">
              {t('overview.live.updated')} <TimeAgo date={live.ts} />
            </span>
          ) : null
        }
      />
      <CardBody>
        {live ? (
          <div className="flex flex-col gap-5">
            <div className="grid grid-cols-3 place-items-center gap-2">
              <div className="flex flex-col items-center gap-1">
                <Gauge value={live.cpu_pct} label={t('live.cpuShort')} size={104} />
                {/* Same caption line as RAM and disk so the three gauges align. */}
                <span className="text-2xs text-fg-subtle">
                  {asset.cpu_cores === null
                    ? EMPTY_VALUE
                    : t('specs.cores', { count: asset.cpu_cores })}
                </span>
              </div>
              <div className="flex flex-col items-center gap-1">
                <Gauge value={memoryPct(live)} label={t('live.ramShort')} size={104} />
                <span className="text-2xs text-fg-subtle">
                  <Bytes value={live.mem_used} /> / <Bytes value={live.mem_total} />
                </span>
              </div>
              <div className="flex flex-col items-center gap-1">
                <Gauge value={diskPct(live)} label={t('live.diskShort')} size={104} />
                <span className="text-2xs text-fg-subtle">
                  <Bytes value={live.disk_used} /> / <Bytes value={live.disk_total} />
                </span>
              </div>
            </div>
            <dl className="grid grid-cols-2 gap-3 border-t border-line-subtle pt-4 sm:grid-cols-4">
              <InlineStat label={t('overview.live.load')}>
                <span className="numeric">{formatNumber(live.load1, { decimals: 2 })}</span>
              </InlineStat>
              <InlineStat label={t('live.inbound')}>
                <Bitrate bps={live.net_rx_bps} />
              </InlineStat>
              <InlineStat label={t('live.outbound')}>
                <Bitrate bps={live.net_tx_bps} />
              </InlineStat>
              <InlineStat
                label={
                  asset.status === 'up' ? t('overview.live.uptime') : t('overview.live.inStatus')
                }
              >
                <span className="numeric">{formatDuration(inStatus)}</span>
              </InlineStat>
            </dl>
          </div>
        ) : (
          <EmptyState
            size="compact"
            icon={<Activity />}
            title={t('overview.live.emptyTitle')}
            description={t('overview.live.emptyDescription')}
            action={
              onInstallAgent ? (
                <Button size="sm" icon={<Bot />} onClick={onInstallAgent}>
                  {t('actions.installAgent')}
                </Button>
              ) : null
            }
          />
        )}
      </CardBody>
    </Card>
  )
}
