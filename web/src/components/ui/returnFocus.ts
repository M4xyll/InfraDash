import { useRef, type RefObject } from 'react'

/** Menu-to-trigger hops followed at most (a submenu inside a menu inside...). */
const MAX_MENU_HOPS = 4

/** The button a menu belongs to: aria-labelledby (Radix), else aria-controls. */
function menuTrigger(menu: Element): Element | null {
  const doc = menu.ownerDocument
  for (const id of (menu.getAttribute('aria-labelledby') ?? '').split(/\s+/)) {
    const label = id ? doc.getElementById(id) : null
    if (label) return label
  }
  if (!menu.id) return null
  return (
    Array.from(doc.querySelectorAll('[aria-controls]')).find((el) =>
      (el.getAttribute('aria-controls') ?? '').split(/\s+/).includes(menu.id),
    ) ?? null
  )
}

/**
 * Where focus should go back to when an overlay opened from `active` closes.
 * Menus close as the overlay opens and their items leave the DOM, so an item
 * of a menu (or of a submenu) resolves to the button that opened it.
 */
export function returnFocusTarget(active: Element | null): HTMLElement | null {
  let el = active
  for (let hop = 0; el && hop <= MAX_MENU_HOPS; hop++) {
    const menu = el.closest('[role="menu"]')
    if (!menu) return el instanceof HTMLElement && el !== el.ownerDocument.body ? el : null
    el = menuTrigger(menu)
  }
  return null
}

export interface ReturnFocus {
  /** Give to a `<FocusOrigin>` rendered inside the overlay content. */
  originRef: RefObject<HTMLElement | null>
  /** Pass as the content's `onCloseAutoFocus`. */
  onCloseAutoFocus: (event: Event) => void
}

/**
 * Focus restoration for Radix dialogs opened without a Trigger (controlled
 * `open` from a button, a menu item, a row action). Radix only returns focus
 * to its Trigger, so focus fell to <body> on close; this sends it back to the
 * element that had it when the content opened (recorded by FocusOrigin).
 * A consumer `onCloseAutoFocus` runs first and keeps control by calling
 * preventDefault.
 */
export function useReturnFocus(onCloseAutoFocus?: (event: Event) => void): ReturnFocus {
  const originRef = useRef<HTMLElement | null>(null)
  return {
    originRef,
    onCloseAutoFocus: (event) => {
      onCloseAutoFocus?.(event)
      if (event.defaultPrevented) return
      const origin = originRef.current
      // Focus that already moved on (a click outside a non-modal dialog) stays put.
      const active = document.activeElement
      if (!origin?.isConnected || (active && active !== document.body)) return
      event.preventDefault()
      origin.focus()
    },
  }
}
