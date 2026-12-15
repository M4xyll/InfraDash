import { Panel } from '@xyflow/react'
import { useTranslation } from 'react-i18next'

import { Spinner } from '@/components/ui/Spinner'

import { useTopologyStore } from '../../state/storeContext'
import type { TopologyState } from '../../state/topologyStore'

const selectBusy = (s: TopologyState) => s.busy

/** "Arranging…" pill while ELK works (layout runs off the main thread). */
export function BusyIndicator() {
  const { t } = useTranslation('topology')
  const busy = useTopologyStore(selectBusy)
  return (
    <Panel position="top-center" className="pointer-events-none mt-3!">
      <div
        role="status"
        aria-live="polite"
        className={
          busy
            ? 'flex animate-fade-in items-center gap-2 rounded-full border border-line bg-surface-2/95 px-3 py-1.5 text-xs text-fg-muted shadow-md backdrop-blur'
            : 'sr-only'
        }
      >
        {busy ? (
          <>
            <Spinner size={12} label={null} className="text-accent" />
            {t('canvas.arranging')}
          </>
        ) : null}
      </div>
    </Panel>
  )
}
