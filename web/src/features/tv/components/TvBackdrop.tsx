import type { FleetHealth } from '@/features/dashboard/lib/fleet'
import { cn } from '@/lib/cn'

const GLOW: Record<FleetHealth, string> = {
  operational: 'bg-[radial-gradient(70%_45%_at_50%_-8%,var(--c-up-soft),transparent)]',
  partial: 'bg-[radial-gradient(70%_45%_at_50%_-8%,var(--c-unknown-soft),transparent)]',
  degraded: 'bg-[radial-gradient(70%_45%_at_50%_-8%,var(--c-degraded-soft),transparent)]',
  down: 'bg-[radial-gradient(70%_45%_at_50%_-8%,var(--c-down-soft),transparent)]',
  empty: '',
}

/** Graticule texture with a faint glow tinted by the fleet's health. */
export function TvBackdrop({ health }: { health: FleetHealth | null }) {
  return (
    <div aria-hidden className="pointer-events-none fixed inset-0 -z-10">
      <div className="absolute inset-0 bg-graticule mask-fade-radial opacity-70" />
      <div
        className={cn(
          'absolute inset-0 transition-opacity duration-1000',
          health ? GLOW[health] : '',
        )}
      />
    </div>
  )
}
