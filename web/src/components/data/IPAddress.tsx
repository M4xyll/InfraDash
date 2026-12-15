import { CopyButton } from '@/components/ui/CopyButton'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE } from '@/lib/format'

export interface IPAddressProps {
  /** Address or CIDR. */
  value: string | null | undefined
  /** Show a copy button on hover/focus (default true). */
  copyable?: boolean
  className?: string
}

/** Monospace IP / CIDR with hover copy. */
export function IPAddress({ value, copyable = true, className }: IPAddressProps) {
  if (!value) return <span className={cn('text-fg-faint', className)}>{EMPTY_VALUE}</span>
  return (
    <span className={cn('group/ip inline-flex max-w-full items-center gap-0.5', className)}>
      <span className="truncate font-mono text-[0.8rem] text-fg">{value}</span>
      {copyable ? (
        <CopyButton
          value={value}
          size="xs"
          className="opacity-0 transition-opacity group-hover/ip:opacity-100 focus-visible:opacity-100 [&_svg]:size-3"
        />
      ) : null}
    </span>
  )
}
