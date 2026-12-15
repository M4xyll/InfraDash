import { useEffect, useState, type RefObject } from 'react'

import { rowsThatFit } from '../lib/paging'

/** Current pixel size of 1rem (the TV scales the root font size with the viewport). */
function remPx(): number {
  const base = Number.parseFloat(getComputedStyle(document.documentElement).fontSize)
  return Number.isFinite(base) && base > 0 ? base : 16
}

/**
 * How many rows of `rowRem` separated by `gapRem` fit in the element, kept
 * current as the screen (and therefore the rem) changes size.
 */
export function useRowsThatFit(
  ref: RefObject<HTMLElement | null>,
  rowRem: number,
  gapRem: number,
): number {
  const [rows, setRows] = useState(1)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const observer = new ResizeObserver(([entry]) => {
      if (!entry) return
      const rem = remPx()
      setRows(rowsThatFit(entry.contentRect.height, rowRem * rem, gapRem * rem))
    })
    observer.observe(el)
    return () => observer.disconnect()
  }, [ref, rowRem, gapRem])
  return rows
}
