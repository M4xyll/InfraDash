import { useEffect } from 'react'

import { useInstanceName } from './useInstanceName'

/** Sets `document.title` to "<page> · <instance name>" while mounted. */
export function useDocumentTitle(page?: string | null): void {
  const instance = useInstanceName()
  useEffect(() => {
    document.title = page ? `${page} · ${instance}` : instance
  }, [page, instance])
}
