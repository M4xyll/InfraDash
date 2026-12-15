import { X } from 'lucide-react'
import { Dialog as DialogPrimitive } from 'radix-ui'
import type { ComponentPropsWithRef, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { FocusOrigin } from './FocusOrigin'
import { useReturnFocus } from './returnFocus'

export const Sheet = DialogPrimitive.Root
export const SheetTrigger = DialogPrimitive.Trigger
export const SheetClose = DialogPrimitive.Close

const widths = {
  sm: 'sm:max-w-sm',
  md: 'sm:max-w-lg',
  lg: 'sm:max-w-2xl',
  xl: 'sm:max-w-4xl',
} as const

export interface SheetContentProps extends Omit<
  ComponentPropsWithRef<typeof DialogPrimitive.Content>,
  'title'
> {
  title: ReactNode
  description?: ReactNode
  icon?: ReactNode
  size?: keyof typeof widths
  /** Sticky footer (form actions). */
  footer?: ReactNode
}

/**
 * Side panel sliding from the right: the standard container for create/edit
 * forms. Body scrolls; header and footer stay visible. On close, focus returns
 * to the element focused when it opened (see useReturnFocus).
 */
export function SheetContent({
  title,
  description,
  icon,
  size = 'md',
  footer,
  className,
  children,
  onCloseAutoFocus,
  ...props
}: SheetContentProps) {
  const { t } = useTranslation()
  const returnFocus = useReturnFocus(onCloseAutoFocus)
  return (
    <DialogPrimitive.Portal>
      <DialogPrimitive.Overlay className="fixed inset-0 z-modal bg-overlay data-[state=closed]:animate-fade-out data-[state=open]:animate-fade-in" />
      <DialogPrimitive.Content
        className={cn(
          'fixed inset-y-0 right-0 z-modal flex w-full flex-col border-l border-line bg-surface-1 shadow-lg focus:outline-none',
          'data-[state=closed]:animate-sheet-out data-[state=open]:animate-sheet-in',
          widths[size],
          className,
        )}
        {...props}
        onCloseAutoFocus={returnFocus.onCloseAutoFocus}
      >
        <FocusOrigin originRef={returnFocus.originRef} />
        <header className="flex items-start gap-3 border-b border-line-subtle px-5 py-4">
          {icon ? (
            <span className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-md border border-line bg-surface-2 text-fg-muted [&_svg]:size-4">
              {icon}
            </span>
          ) : null}
          <div className="min-w-0 flex-1">
            <DialogPrimitive.Title className="text-lg font-display text-fg">
              {title}
            </DialogPrimitive.Title>
            {description ? (
              <DialogPrimitive.Description className="mt-0.5 text-sm text-fg-subtle">
                {description}
              </DialogPrimitive.Description>
            ) : (
              <DialogPrimitive.Description className="sr-only">{title}</DialogPrimitive.Description>
            )}
          </div>
          <DialogPrimitive.Close
            aria-label={t('common:actions.close')}
            className="-mt-1 -mr-1 grid size-8 place-items-center rounded-md text-fg-subtle transition-colors hover:bg-surface-2 hover:text-fg"
          >
            <X className="size-4" aria-hidden />
          </DialogPrimitive.Close>
        </header>
        <div className="min-h-0 flex-1 overflow-y-auto px-5 py-5">{children}</div>
        {footer ? (
          <footer className="flex items-center justify-end gap-2 border-t border-line-subtle bg-surface-2/50 px-5 py-3">
            {footer}
          </footer>
        ) : null}
      </DialogPrimitive.Content>
    </DialogPrimitive.Portal>
  )
}
