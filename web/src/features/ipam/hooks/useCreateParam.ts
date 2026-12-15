import { useCallback } from 'react'
import { useSearchParams } from 'react-router'

/**
 * `?create=1` support: the command palette links to `/ipam?create=1` to open
 * the create dialog. Returns whether it is set and a function that removes it
 * (call it when the dialog closes so a reload does not reopen it).
 */
export function useCreateParam(): [boolean, () => void] {
  const [params, setParams] = useSearchParams()
  const requested = params.get('create') === '1'
  const clear = useCallback(() => {
    setParams(
      (prev) => {
        if (!prev.has('create')) return prev
        const next = new URLSearchParams(prev)
        next.delete('create')
        return next
      },
      { replace: true },
    )
  }, [setParams])
  return [requested, clear]
}
