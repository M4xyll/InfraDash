import type { ComponentPropsWithRef, ReactNode } from 'react'

import { cn } from '@/lib/cn'

import { buttonClasses, type ButtonSize, type ButtonVariant } from './buttonStyles'
import { Spinner } from './Spinner'
import { Tooltip } from './Tooltip'

const squares: Record<ButtonSize, string> = {
  xs: 'size-6 px-0',
  sm: 'size-7 px-0',
  md: 'size-8 px-0',
  lg: 'size-10 px-0',
}

export interface IconButtonProps extends Omit<ComponentPropsWithRef<'button'>, 'children'> {
  /** Accessible name, also shown as tooltip. Required: icon-only buttons need a label. */
  label: string
  icon: ReactNode
  variant?: ButtonVariant
  size?: ButtonSize
  loading?: boolean
  /** Show the label in a tooltip (default true). */
  tooltip?: boolean
  tooltipSide?: 'top' | 'right' | 'bottom' | 'left'
}

/** Square icon-only button with an accessible label and tooltip. */
export function IconButton({
  label,
  icon,
  variant = 'ghost',
  size = 'md',
  loading = false,
  tooltip = true,
  tooltipSide = 'bottom',
  className,
  disabled,
  type,
  ...props
}: IconButtonProps) {
  const button = (
    <button
      type={type ?? 'button'}
      aria-label={label}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      className={cn(buttonClasses(variant, size), squares[size], className)}
      {...props}
    >
      {loading ? <Spinner size={14} label={null} /> : icon}
    </button>
  )
  if (!tooltip) return button
  return (
    <Tooltip content={label} side={tooltipSide}>
      {button}
    </Tooltip>
  )
}
