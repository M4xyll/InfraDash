import { useState } from 'react'

/**
 * Counter that increases each time `open` turns true. Used as a React key so
 * a dialog's form starts fresh on every opening while the closing animation
 * still plays with the previous content.
 */
export function useOpenSession(open: boolean): number {
  const [session, setSession] = useState(open ? 1 : 0)
  const [wasOpen, setWasOpen] = useState(open)
  if (open !== wasOpen) {
    setWasOpen(open)
    if (open) setSession(session + 1)
  }
  return session
}
