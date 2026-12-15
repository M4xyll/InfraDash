import type { AssetDetail } from '@/api/types'

import { AgentCard } from '../overview/AgentCard'
import { CostCard } from '../overview/CostCard'
import { FilesystemsCard } from '../overview/FilesystemsCard'
import { InterfacesCard } from '../overview/InterfacesCard'
import { LiveGaugesCard } from '../overview/LiveGaugesCard'
import { NotesCard } from '../overview/NotesCard'
import { PlacementCard } from '../overview/PlacementCard'
import { SpecsCard } from '../overview/SpecsCard'

/** Overview: live usage, specs, interfaces and filesystems; context cards on the side. */
export function OverviewTab({
  asset,
  onInstallAgent,
  onShowChildren,
}: {
  asset: AssetDetail
  /** Set when the user may enroll an agent for this asset. */
  onInstallAgent?: () => void
  onShowChildren?: () => void
}) {
  return (
    <div className="grid grid-cols-1 gap-4 xl:grid-cols-3">
      <div className="flex min-w-0 flex-col gap-4 xl:col-span-2">
        <LiveGaugesCard asset={asset} onInstallAgent={onInstallAgent} />
        <SpecsCard asset={asset} />
        {asset.interfaces.length > 0 ? <InterfacesCard interfaces={asset.interfaces} /> : null}
        {asset.filesystems.length > 0 ? <FilesystemsCard filesystems={asset.filesystems} /> : null}
      </div>
      <div className="flex min-w-0 flex-col gap-4">
        {asset.kind !== 'container' ? (
          <AgentCard asset={asset} onInstallAgent={onInstallAgent} />
        ) : null}
        <PlacementCard asset={asset} onShowChildren={onShowChildren} />
        <CostCard asset={asset} />
        <NotesCard asset={asset} />
      </div>
    </div>
  )
}
