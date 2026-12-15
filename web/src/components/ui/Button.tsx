import { Slot } from 'radix-ui'
import type { ComponentPropsWithRef, ReactNode } from 'react'

import { buttonClasses, type ButtonSize, type ButtonVariant } from './buttonStyles'
import { Spinner } from './Spinner'

export interface ButtonProps extends ComponentPropsWithRef<'button'> {
  variant?: ButtonVariant
  size?: ButtonSize
  /** Shows a spinner, disables the button and sets aria-busy. */
  loading?: boolean
  /** Icon rendered before the label (replaced by the spinner while loading). */
  icon?: ReactNode
  /** Icon rendered after the label. */
  iconEnd?: ReactNode
  /** Render the child element (e.g. a <Link>) with button styles. */
  asChild?: boolean
}

/** The InfraDash button. Default variant: secondary; use primary once per view. */
export function Button({
  variant = 'secondary',
  size = 'md',
  loading = false,
  icon,
  iconEnd,
  asChild = false,
  className,
  disabled,
  children,
  type,
  ...props
}: ButtonProps) {
  const classes = buttonClasses(variant, size, className)
  if (asChild) {
    return (
      <Slot.Root className={classes} {...props}>
        {children}
      </Slot.Root>
    )
  }
  return (
    <button
      type={type ?? 'button'}
      className={classes}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      {...props}
    >
      {loading ? <Spinner size={14} label={null} /> : icon}
      {children}
      {iconEnd}
    </button>
  )
}
