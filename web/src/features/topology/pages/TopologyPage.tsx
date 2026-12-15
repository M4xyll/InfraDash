import { ReactFlowProvider } from '@xyflow/react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { terminateElk } from '@/lib/elk/elk'
import { useDocumentTitle } from '@/lib/hooks/useDocumentTitle'

import { TopologyWorkspace } from '../components/TopologyWorkspace'
import { readJSON } from '@/lib/storage'
import { parsePrefs, PREFS_STORAGE_KEY } from '../lib/viewPrefs'
import { TopologyStoreContext } from '../state/storeContext'
import { TopologyStore } from '../state/topologyStore'

/** /topology: the interactive infrastructure map. */
export function TopologyPage() {
  const { t } = useTranslation('topology')
  useDocumentTitle(t('topology.title'))
  const [store] = useState(
    () => new TopologyStore(parsePrefs(readJSON<unknown>(PREFS_STORAGE_KEY, null)).direction),
  )

  useEffect(
    () => () => {
      store.dispose()
      // The ELK worker holds a few MB; start it again on the next visit.
      void terminateElk()
    },
    [store],
  )

  return (
    <TopologyStoreContext value={store}>
      <ReactFlowProvider>
        <TopologyWorkspace store={store} />
      </ReactFlowProvider>
    </TopologyStoreContext>
  )
}
