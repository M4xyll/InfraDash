import { useCallback, useState } from 'react'

/**
 * Dialog target kept after closing so the exit animation still has content
 * to render; `open` drives the dialog.
 */
export function useDialogState<T>() {
  const [target, setTarget] = useState<T | null>(null)
  const [open, setOpen] = useState(false)
  const show = useCallback((next: T) => {
    setTarget(next)
    setOpen(true)
  }, [])
  const onOpenChange = useCallback((next: boolean) => setOpen(next), [])
  return { target, open, show, onOpenChange }
}
