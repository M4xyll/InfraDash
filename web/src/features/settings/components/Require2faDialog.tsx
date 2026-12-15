import { ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/ui/ConfirmDialog'

export interface Require2faDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** The current user already has TOTP (otherwise they are affected too). */
  selfEnrolled: boolean
  onConfirm: () => void
}

/** Explains the consequences of enforcing two-factor authentication before it is switched on. */
export function Require2faDialog({
  open,
  onOpenChange,
  selfEnrolled,
  onConfirm,
}: Require2faDialogProps) {
  const { t } = useTranslation('settings')
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      tone="default"
      title={t('require2fa.title')}
      description={t('require2fa.description')}
      confirmLabel={t('require2fa.confirm')}
      onConfirm={onConfirm}
    >
      <ul className="flex list-disc flex-col gap-1.5 pl-5 text-sm text-fg-muted marker:text-fg-faint">
        <li>{t('require2fa.effectUsers')}</li>
        <li>{t('require2fa.effectTokens')}</li>
        <li>{t('require2fa.effectSave')}</li>
      </ul>
      {!selfEnrolled ? (
        <p className="flex items-start gap-2 rounded-md border border-degraded/30 bg-degraded-soft px-3 py-2 text-sm text-fg">
          <ShieldAlert className="mt-0.5 size-4 shrink-0 text-degraded" aria-hidden />
          {t('require2fa.selfWarning')}
        </p>
      ) : null}
    </ConfirmDialog>
  )
}
