import { useCallback } from 'react'
import { useSearchParams } from 'react-router'

/**
 * Open state of a page's create dialog, kept in `?create=1` so the command
 * palette and links can open it; closing removes the parameter.
 */
export function useCreateParam(): [boolean, (open: boolean) => void] {
  const [searchParams, setSearchParams] = useSearchParams()
  const open = searchParams.get('create') === '1'
  const setOpen = useCallback(
    (next: boolean) =>
      setSearchParams(
        (prev) => {
          const params = new URLSearchParams(prev)
          if (next) params.set('create', '1')
          else params.delete('create')
          return params
        },
        { replace: !next },
      ),
    [setSearchParams],
  )
  return [open, setOpen]
}
