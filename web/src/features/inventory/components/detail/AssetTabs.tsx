import {
  Archive,
  Database,
  Gauge,
  Layers,
  LayoutDashboard,
  Network,
  Radar,
  Zap,
  type LucideIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { AssetDetail, TimeRange } from '@/api/types'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/Tabs'
import { AssetEnergyTab } from '@/features/energy/components/AssetEnergyTab'

import type { DetailTab } from '../../lib/detailTabs'

import { BackupsTab } from './tabs/BackupsTab'
import { ChildrenTab } from './tabs/ChildrenTab'
import { MetricsTab } from './tabs/MetricsTab'
import { MonitoringTab } from './tabs/MonitoringTab'
import { NetworkTab } from './tabs/NetworkTab'
import { OverviewTab } from './tabs/OverviewTab'
import { StorageTab } from './tabs/StorageTab'

const ICONS: Record<DetailTab, LucideIcon> = {
  overview: LayoutDashboard,
  metrics: Gauge,
  children: Layers,
  network: Network,
  storage: Database,
  backups: Archive,
  monitoring: Radar,
  energy: Zap,
}

export interface AssetTabsProps {
  asset: AssetDetail
  tabs: readonly DetailTab[]
  tab: DetailTab
  onTabChange: (tab: DetailTab) => void
  range: TimeRange
  onRangeChange: (range: TimeRange) => void
  onInstallAgent?: () => void
}

/**
 * Tabs of the asset page. Inactive panels are unmounted, so each tab only
 * fetches its data once opened.
 */
export function AssetTabs({
  asset,
  tabs,
  tab,
  onTabChange,
  range,
  onRangeChange,
  onInstallAgent,
}: AssetTabsProps) {
  const { t } = useTranslation('inventory')
  return (
    <Tabs value={tab} onValueChange={(v) => onTabChange(v as DetailTab)}>
      <TabsList aria-label={t('tabs.label')}>
        {tabs.map((id) => {
          const Icon = ICONS[id]
          return (
            <TabsTrigger
              key={id}
              value={id}
              icon={<Icon aria-hidden />}
              count={
                id === 'children' && asset.children_count > 0 ? asset.children_count : undefined
              }
            >
              {t(`tabs.${id}`)}
            </TabsTrigger>
          )
        })}
      </TabsList>
      <TabsContent value="overview">
        <OverviewTab
          asset={asset}
          onInstallAgent={onInstallAgent}
          onShowChildren={tabs.includes('children') ? () => onTabChange('children') : undefined}
        />
      </TabsContent>
      {tabs.includes('metrics') ? (
        <TabsContent value="metrics">
          <MetricsTab assetId={asset.id} range={range} onRangeChange={onRangeChange} />
        </TabsContent>
      ) : null}
      {tabs.includes('children') ? (
        <TabsContent value="children">
          <ChildrenTab asset={asset} />
        </TabsContent>
      ) : null}
      {tabs.includes('network') ? (
        <TabsContent value="network">
          <NetworkTab asset={asset} range={range} onRangeChange={onRangeChange} />
        </TabsContent>
      ) : null}
      {tabs.includes('storage') ? (
        <TabsContent value="storage">
          <StorageTab assetId={asset.id} />
        </TabsContent>
      ) : null}
      {tabs.includes('backups') ? (
        <TabsContent value="backups">
          <BackupsTab assetId={asset.id} />
        </TabsContent>
      ) : null}
      {tabs.includes('monitoring') ? (
        <TabsContent value="monitoring">
          <MonitoringTab asset={asset} />
        </TabsContent>
      ) : null}
      {tabs.includes('energy') ? (
        <TabsContent value="energy">
          <AssetEnergyTab asset={asset} />
        </TabsContent>
      ) : null}
    </Tabs>
  )
}
