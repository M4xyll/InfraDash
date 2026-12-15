import type { ComponentPropsWithRef, ReactNode } from 'react'

import { cn } from '@/lib/cn'

export interface CardProps extends ComponentPropsWithRef<'div'> {
  /** Adds hover feedback for clickable cards (wrap in a link or pass onClick). */
  interactive?: boolean
  /** Removes inner padding (tables, charts that bleed to the edge). */
  flush?: boolean
}

/** Bordered surface. Compose with CardHeader / CardBody / CardFooter. */
export function Card({ interactive, flush, className, ...props }: CardProps) {
  return (
    <div
      className={cn(
        'relative flex min-w-0 flex-col panel',
        interactive &&
          'transition-[border-color,box-shadow,transform] duration-150 hover:border-line-strong hover:shadow-md',
        !flush && '[&>[data-slot=card-body]]:p-4',
        className,
      )}
      {...props}
    />
  )
}

export interface CardHeaderProps extends Omit<ComponentPropsWithRef<'div'>, 'title'> {
  title?: ReactNode
  description?: ReactNode
  /** Icon shown before the title. */
  icon?: ReactNode
  /** Right-aligned actions. */
  actions?: ReactNode
}

export function CardHeader({
  title,
  description,
  icon,
  actions,
  className,
  children,
  ...props
}: CardHeaderProps) {
  return (
    <div
      data-slot="card-header"
      className={cn(
        'flex items-start justify-between gap-3 border-b border-line-subtle px-4 py-3',
        className,
      )}
      {...props}
    >
      <div className="flex min-w-0 items-start gap-2.5">
        {icon ? <span className="mt-0.5 flex text-fg-subtle [&_svg]:size-4">{icon}</span> : null}
        <div className="min-w-0">
          {title ? <h3 className="truncate text-md font-semibold text-fg">{title}</h3> : null}
          {description ? <p className="mt-0.5 text-xs text-fg-subtle">{description}</p> : null}
          {children}
        </div>
      </div>
      {actions ? <div className="flex shrink-0 items-center gap-1.5">{actions}</div> : null}
    </div>
  )
}

export function CardBody({ className, ...props }: ComponentPropsWithRef<'div'>) {
  return <div data-slot="card-body" className={cn('min-w-0 flex-1', className)} {...props} />
}

export function CardFooter({ className, ...props }: ComponentPropsWithRef<'div'>) {
  return (
    <div
      data-slot="card-footer"
      className={cn(
        'flex items-center justify-end gap-2 border-t border-line-subtle bg-surface-2/40 px-4 py-2.5',
        className,
      )}
      {...props}
    />
  )
}
