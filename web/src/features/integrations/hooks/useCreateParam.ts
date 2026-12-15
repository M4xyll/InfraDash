import { useCallback } from 'react'
import { useSearchParams } from 'react-router'

/**
 * Open state of a page's create dialog, kept in `?create=1` so the command
 * palette (and shared links) can open it. Closing removes the parameter.
 */
export function useCreateParam(): [boolean, (open: boolean) => void] {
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
