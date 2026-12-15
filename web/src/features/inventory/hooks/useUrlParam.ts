import { useCallback } from 'react'
import { useSearchParams } from 'react-router'

/**
 * A string URL parameter with a fallback, for tabs and time ranges that are
 * worth sharing in a link. The default value is not written to the URL.
 */
export function useUrlParam<V extends string>(
  key: string,
  parse: (raw: string | null) => V,
  fallback: V,
): [V, (value: V) => void] {
  const [params, setParams] = useSearchParams()
  const value = parse(params.get(key))
  const setValue = useCallback(
    (next: V) => {
      setParams(
        (prev) => {
          const p = new URLSearchParams(prev)
          if (next === fallback) p.delete(key)
          else p.set(key, next)
          return p
        },
        { replace: true },
      )
    },
    [key, fallback, setParams],
  )
  return [value, setValue]
}
