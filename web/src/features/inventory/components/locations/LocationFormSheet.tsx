import { useState } from 'react'

import type { Location } from '@/api/types'
import { Sheet } from '@/components/ui/Sheet'

import { LocationFormContent } from './LocationFormContent'

/** Create / edit sheet of a location. */
export function LocationFormSheet({
  open,
  onOpenChange,
  location,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** null = create. */
  location: Location | null
}) {
  const [session, setSession] = useState(0)
  const [wasOpen, setWasOpen] = useState(open)
  if (open !== wasOpen) {
    setWasOpen(open)
    if (open) setSession((s) => s + 1)
  }
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <LocationFormContent key={session} location={location} onDone={() => onOpenChange(false)} />
    </Sheet>
  )
}
