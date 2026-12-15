import { X } from 'lucide-react'
import { Dialog as DialogPrimitive } from 'radix-ui'
import type { ComponentPropsWithRef, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { FocusOrigin } from './FocusOrigin'
import { useReturnFocus } from './returnFocus'

export const Dialog = DialogPrimitive.Root
export const DialogTrigger = DialogPrimitive.Trigger
export const DialogClose = DialogPrimitive.Close

const widths = {
  sm: 'max-w-sm',
  md: 'max-w-md',
  lg: 'max-w-xl',
  xl: 'max-w-3xl',
} as const

export interface DialogContentProps extends Omit<
  ComponentPropsWithRef<typeof DialogPrimitive.Content>,
  'title'
> {
  title: ReactNode
  description?: ReactNode
  /** Icon shown before the title. */
  icon?: ReactNode
  size?: keyof typeof widths
  /** Hide the close button and ignore Escape / outside clicks (blocking dialogs). */
  dismissible?: boolean
  footer?: ReactNode
}

/**
 * Centered modal. Focus is trapped by Radix and, on close, returns to the
 * element focused when it opened (or the trigger of the menu it came from),
 * even without a DialogTrigger. Escape closes it unless `dismissible={false}`.
 */
export function DialogContent({
  title,
  description,
  icon,
  size = 'md',
  dismissible = true,
  footer,
  className,
  children,
  onEscapeKeyDown,
  onPointerDownOutside,
  onInteractOutside,
  onCloseAutoFocus,
  ...props
}: DialogContentProps) {
  const { t } = useTranslation()
  const returnFocus = useReturnFocus(onCloseAutoFocus)
  return (
    <DialogPrimitive.Portal>
      <DialogPrimitive.Overlay className="fixed inset-0 z-modal bg-overlay backdrop-blur-[2px] data-[state=closed]:animate-fade-out data-[state=open]:animate-fade-in" />
      <DialogPrimitive.Content
        onEscapeKeyDown={(e) => {
          if (!dismissible) e.preventDefault()
          onEscapeKeyDown?.(e)
        }}
        onPointerDownOutside={(e) => {
          if (!dismissible) e.preventDefault()
          onPointerDownOutside?.(e)
        }}
        onInteractOutside={(e) => {
          if (!dismissible) e.preventDefault()
          onInteractOutside?.(e)
        }}
        className={cn(
          // Centred with the `translate` property; the open/close keyframes only use
          // `transform`, so the dialog stays centred after (or without) animation.
          'fixed top-1/2 left-1/2 z-modal flex max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] -translate-x-1/2 -translate-y-1/2 flex-col',
          'rounded-xl border border-line bg-surface-1 shadow-lg focus:outline-none',
          'data-[state=closed]:animate-dialog-out data-[state=open]:animate-dialog-in',
          widths[size],
          className,
        )}
        {...props}
        onCloseAutoFocus={returnFocus.onCloseAutoFocus}
      >
        <FocusOrigin originRef={returnFocus.originRef} />
        <div className="flex items-start gap-3 px-5 pt-5 pb-3">
          {icon ? (
            <span className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-md border border-line bg-surface-2 text-fg-muted [&_svg]:size-4">
              {icon}
            </span>
          ) : null}
          <div className="min-w-0 flex-1">
            <DialogPrimitive.Title className="text-lg font-semibold text-fg">
              {title}
            </DialogPrimitive.Title>
            {description ? (
              <DialogPrimitive.Description className="mt-1 text-sm text-fg-subtle">
                {description}
              </DialogPrimitive.Description>
            ) : (
              <DialogPrimitive.Description className="sr-only">{title}</DialogPrimitive.Description>
            )}
          </div>
          {dismissible ? (
            <DialogPrimitive.Close
              aria-label={t('common:actions.close')}
              className="-mt-1 -mr-1 grid size-8 place-items-center rounded-md text-fg-subtle transition-colors hover:bg-surface-2 hover:text-fg"
            >
              <X className="size-4" aria-hidden />
            </DialogPrimitive.Close>
          ) : null}
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto px-5 pb-5">{children}</div>
        {footer ? <DialogFooter>{footer}</DialogFooter> : null}
      </DialogPrimitive.Content>
    </DialogPrimitive.Portal>
  )
}

/** Right-aligned action row, separated from the body. */
export function DialogFooter({ className, ...props }: ComponentPropsWithRef<'div'>) {
  return (
    <div
      className={cn(
        'flex flex-col-reverse gap-2 rounded-b-xl border-t border-line-subtle bg-surface-2/50 px-5 py-3 sm:flex-row sm:justify-end',
        className,
      )}
      {...props}
    />
  )
}
