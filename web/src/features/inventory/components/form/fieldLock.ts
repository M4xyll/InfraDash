import type { Source } from '@/api/types'

import { isDiscoveredField } from '../../lib/assetSchema'

/** Which fields discovery owns on the asset being edited, and the hint to show. */
export interface FieldLock {
  locked: (field: string) => boolean
  hint: (field: string) => string | undefined
}

/** No lock (create, manual assets). */
export const NO_LOCK: FieldLock = { locked: () => false, hint: () => undefined }

/** Lock of an existing asset: discovery-owned fields are read-only. */
export function fieldLock(source: Source, hint: string): FieldLock {
  return {
    locked: (field) => isDiscoveredField(source, field),
    hint: (field) => (isDiscoveredField(source, field) ? hint : undefined),
  }
}
