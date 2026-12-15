import { cn } from '@/lib/cn'

export interface LogoMarkProps {
  size?: number
  className?: string
  /** Accessible name; decorative when omitted. */
  title?: string
}

/**
 * The InfraDash mark: a root node (the dedicated server, in the signal
 * accent) branching to its children: a VM to the right, a container below,
 * joined by orthogonal links like the topology graph. Built on a 32-unit
 * grid with 2.5-unit strokes so it stays crisp at 16 px.
 */
export function LogoMark({ size = 24, className, title }: LogoMarkProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 32 32"
      fill="none"
      role={title ? 'img' : undefined}
      aria-label={title}
      aria-hidden={title ? undefined : true}
      className={cn('shrink-0', className)}
    >
      {title ? <title>{title}</title> : null}
      {/* links */}
      <path
        d="M14.5 8.75H19.5M8.75 14.5V20.5Q8.75 23.25 11.5 23.25H17.5"
        stroke="currentColor"
        strokeOpacity="0.55"
        strokeWidth="2.5"
        strokeLinecap="round"
      />
      {/* root: dedicated server */}
      <rect x="3" y="3" width="11.5" height="11.5" rx="3.25" fill="var(--c-accent)" />
      <rect
        x="6.25"
        y="7.75"
        width="5"
        height="2"
        rx="1"
        fill="var(--c-accent-fg)"
        fillOpacity="0.55"
      />
      {/* children: VM (right), container (bottom-right) */}
      <rect
        x="20.25"
        y="4.25"
        width="9"
        height="9"
        rx="2.5"
        stroke="currentColor"
        strokeWidth="2.5"
      />
      <rect x="18.75" y="18.75" width="9" height="9" rx="2.5" fill="currentColor" />
    </svg>
  )
}
