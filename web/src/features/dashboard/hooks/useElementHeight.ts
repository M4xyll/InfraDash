import { useEffect, useState } from 'react'

/**
 * Content height of an element in CSS pixels (0 until measured), kept current
 * with a ResizeObserver. Returns a callback ref, so an element mounted later
 * (after an empty state) is observed too. Measure a box whose size does not
 * depend on what is drawn from the value, or the two will chase each other.
 */
export function useElementHeight<T extends HTMLElement>(): [(el: T | null) => void, number] {
  const [element, setElement] = useState<T | null>(null)
  const [height, setHeight] = useState(0)
  useEffect(() => {
    if (!element || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(([entry]) => {
      if (entry) setHeight(Math.round(entry.contentRect.height))
    })
    observer.observe(element)
    return () => observer.disconnect()
  }, [element])
  return [setElement, height]
}
