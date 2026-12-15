import { useState } from 'react'

import type { Asset, AssetKind, AssetRef } from '@/api/types'
import { Sheet } from '@/components/ui/Sheet'

import { AssetFormContent } from './AssetFormContent'

/** What the sheet edits: a new asset (optionally under a host) or an existing one. */
export type AssetFormMode =
  { type: 'create'; kind: AssetKind; parent?: AssetRef | null } | { type: 'edit'; asset: Asset }

export interface AssetFormSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  mode: AssetFormMode
  /** Called with the saved asset (after the success toast). */
  onSaved?: (asset: Asset) => void
}

/** Create / edit sheet of an asset. The form restarts from fresh values at every opening. */
export function AssetFormSheet({ open, onOpenChange, mode, onSaved }: AssetFormSheetProps) {
  const [session, setSession] = useState(0)
  const [wasOpen, setWasOpen] = useState(open)
  if (open !== wasOpen) {
    setWasOpen(open)
    if (open) setSession((s) => s + 1)
  }
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <AssetFormContent
        key={session}
        mode={mode}
        onDone={(asset) => {
          onOpenChange(false)
          if (asset) onSaved?.(asset)
        }}
        onCancel={() => onOpenChange(false)}
      />
    </Sheet>
  )
}
