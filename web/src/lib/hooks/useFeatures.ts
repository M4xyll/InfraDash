import { useCallback } from 'react'

import { usePublicSettings } from '@/api/hooks/usePublicSettings'
import { isFeatureEnabled, type Feature } from '@/lib/features'

export interface Features {
  /** Whether the module is on (server default until the settings are loaded). */
  enabled: (feature: Feature) => boolean
  /** The settings are loaded: `enabled` reflects the server. */
  ready: boolean
}

/** Optional modules switched on for this instance (`GET /settings/public`). */
export function useFeatures(): Features {
  const { data } = usePublicSettings()
  const enabled = useCallback((feature: Feature) => isFeatureEnabled(data, feature), [data])
  return { enabled, ready: data !== undefined }
}

/** Shorthand for one module. */
export function useFeature(feature: Feature): boolean {
  return useFeatures().enabled(feature)
}
