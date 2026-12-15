import { useCallback } from 'react'
import { useSearchParams } from 'react-router'

/**
 * Open state of a page's create sheet, kept in `?create=1` so the command
 * palette ("Add a server") can deep-link to it. Closing removes the
 * parameter; both directions replace the history entry.
 */
export function useCreateParam(): [open: boolean, setOpen: (open: boolean) => void] {
  const [params, setParams] = useSearchParams()
  const open = params.get('create') === '1'
  const setOpen = useCallback(
    (next: boolean) => {
      setParams(
        (prev) => {
          const p = new URLSearchParams(prev)
          if (next) p.set('create', '1')
          else p.delete('create')
          return p
        },
        { replace: true },
      )
    },
    [setParams],
  )
  return [open, setOpen]
}
