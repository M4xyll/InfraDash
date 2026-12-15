import { cn } from '@/lib/cn'

export type ButtonVariant = 'primary' | 'secondary' | 'outline' | 'ghost' | 'danger'
export type ButtonSize = 'xs' | 'sm' | 'md' | 'lg'

const base =
  'relative inline-flex select-none items-center justify-center gap-1.5 whitespace-nowrap rounded-md font-medium ' +
  'transition-[background-color,border-color,color,box-shadow,transform] duration-150 ease-out ' +
  'active:not-disabled:scale-[0.98] disabled:opacity-50 aria-disabled:opacity-50 ' +
  'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus'

const variants: Record<ButtonVariant, string> = {
  primary:
    'bg-accent text-accent-fg shadow-xs hover:not-disabled:bg-accent-hover [&_svg]:text-accent-fg/85',
  secondary:
    'border border-line bg-surface-2 text-fg shadow-xs hover:not-disabled:border-line-strong hover:not-disabled:bg-surface-3',
  outline: 'border border-line-strong bg-transparent text-fg hover:not-disabled:bg-surface-2',
  ghost: 'bg-transparent text-fg-muted hover:not-disabled:bg-surface-2 hover:not-disabled:text-fg',
  danger: 'bg-danger text-danger-fg shadow-xs hover:not-disabled:bg-danger-hover',
}

const sizes: Record<ButtonSize, string> = {
  xs: 'h-6 px-2 text-xs [&_svg]:size-3.5',
  sm: 'h-7 px-2.5 text-sm [&_svg]:size-3.5',
  md: 'h-8 px-3 text-sm [&_svg]:size-4',
  lg: 'h-10 px-4 text-base [&_svg]:size-4',
}

/** Button classes, for elements that cannot use <Button> directly. */
export function buttonClasses(
  variant: ButtonVariant = 'secondary',
  size: ButtonSize = 'md',
  className?: string,
) {
  return cn(base, variants[variant], sizes[size], className)
}
