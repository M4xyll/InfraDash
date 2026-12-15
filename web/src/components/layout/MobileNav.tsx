import { X } from 'lucide-react'
import { Dialog as DialogPrimitive } from 'radix-ui'
import { useTranslation } from 'react-i18next'

import { Logo } from '@/components/brand/Logo'
import { FocusOrigin } from '@/components/ui/FocusOrigin'
import { useReturnFocus } from '@/components/ui/returnFocus'

import { FleetStrip } from './FleetStrip'
import { SidebarNav } from './SidebarNav'

/** Drawer navigation for small screens. */
export function MobileNav({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  // Opened from the topbar button without a Radix Trigger: return focus to it.
  const returnFocus = useReturnFocus()
  return (
    <DialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="fixed inset-0 z-modal bg-overlay data-[state=closed]:animate-fade-out data-[state=open]:animate-fade-in lg:hidden" />
        <DialogPrimitive.Content
          className="fixed inset-y-0 left-0 z-modal flex w-72 max-w-[85vw] flex-col border-r border-line bg-bg shadow-lg focus:outline-none data-[state=closed]:animate-drawer-out data-[state=open]:animate-drawer-in lg:hidden"
          onCloseAutoFocus={returnFocus.onCloseAutoFocus}
        >
          <FocusOrigin originRef={returnFocus.originRef} />
          <DialogPrimitive.Title className="sr-only">{t('layout:nav.label')}</DialogPrimitive.Title>
          <DialogPrimitive.Description className="sr-only">
            {t('layout:nav.drawerDescription')}
          </DialogPrimitive.Description>
          <div className="flex h-(--topbar-height) items-center justify-between px-4">
            <Logo size={22} />
            <DialogPrimitive.Close
              aria-label={t('common:actions.close')}
              className="grid size-8 place-items-center rounded-md text-fg-subtle hover:bg-surface-2 hover:text-fg"
            >
              <X className="size-4" aria-hidden />
            </DialogPrimitive.Close>
          </div>
          <FleetStrip collapsed={false} />
          <div className="min-h-0 flex-1 overflow-y-auto">
            <SidebarNav onNavigate={() => onOpenChange(false)} />
          </div>
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}
