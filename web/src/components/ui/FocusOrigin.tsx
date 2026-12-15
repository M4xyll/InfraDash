import { useEffect, useState, type RefObject } from 'react'

import { returnFocusTarget } from './returnFocus'

/**
 * Records, inside an overlay's content, the element focus returns to on close
 * (see useReturnFocus). It reads during the first render rather than in an
 * effect because the commit that mounts the content can also remove the
 * opener (a menu closing without an exit animation), after which
 * document.activeElement is <body>. Renders nothing.
 */
export function FocusOrigin({ originRef }: { originRef: RefObject<HTMLElement | null> }) {
  const [origin] = useState(() => returnFocusTarget(document.activeElement))
  useEffect(() => {
    originRef.current = origin
  }, [origin, originRef])
  return null
}
