import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/Skeleton'

/** Loading state shaped like the tree it replaces (internet, sites, servers). */
export function CanvasSkeleton() {
  const { t } = useTranslation('topology')
  return (
    <div
      role="status"
      aria-label={t('canvas.loading')}
      className="relative flex size-full flex-col items-center gap-14 overflow-hidden pt-16"
    >
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0 bg-graticule mask-fade-radial opacity-60"
      />
      <Skeleton className="relative size-16 rounded-full" />
      <div className="relative flex gap-10">
        {[0, 1, 2].map((i) => (
          <Skeleton
            key={i}
            className="h-12 w-56 rounded-lg max-md:last:hidden max-sm:[&:nth-child(2)]:hidden"
          />
        ))}
      </div>
      <div className="relative flex gap-6">
        {[0, 1, 2, 3, 4].map((i) => (
          <Skeleton
            key={i}
            className="h-28 w-56 rounded-lg max-sm:[&:nth-child(n+2)]:hidden max-lg:[&:nth-child(n+4)]:hidden"
          />
        ))}
      </div>
      <div className="relative flex gap-4 max-sm:hidden">
        {[0, 1, 2, 3, 4, 5].map((i) => (
          <Skeleton key={i} className="h-9 w-44 rounded-full max-lg:[&:nth-child(n+4)]:hidden" />
        ))}
      </div>
    </div>
  )
}
