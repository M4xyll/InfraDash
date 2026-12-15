import { lazy, Suspense } from 'react'

import type { ChangePasswordDialogProps } from './ChangePasswordDialog'

const ChangePasswordDialog = lazy(async () => ({
  default: (await import('./ChangePasswordDialog')).ChangePasswordDialog,
}))

/**
 * Code-split ChangePasswordDialog (keeps the form stack out of the initial
 * bundle). Mounted only while open.
 */
export function LazyChangePasswordDialog(props: ChangePasswordDialogProps) {
  if (!props.open) return null
  return (
    <Suspense fallback={null}>
      <ChangePasswordDialog {...props} />
    </Suspense>
  )
}
