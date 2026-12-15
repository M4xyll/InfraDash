import { RadioTower } from 'lucide-react'
import { useCallback, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { Dialog } from '@/components/ui/Dialog'

import { WizardBody } from './WizardBody'

export interface AddAgentWizardProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/**
 * "Add an agent" flow in a dialog. Each opening starts fresh; closing while
 * the one-time command is on screen asks for confirmation first.
 */
export function AddAgentWizard({ open, onOpenChange }: AddAgentWizardProps) {
  const { t } = useTranslation('agents')
  // True while the one-time command is on screen (set by the body, read on close).
  const locked = useRef(false)
  const setLocked = useCallback((value: boolean) => {
    locked.current = value
  }, [])
  const [confirmClose, setConfirmClose] = useState(false)
  const [session, setSession] = useState({ open, count: 0 })
  if (session.open !== open) setSession({ open, count: open ? session.count + 1 : session.count })

  const handleOpenChange = (next: boolean) => {
    if (!next && locked.current) {
      setConfirmClose(true)
      return
    }
    onOpenChange(next)
  }

  return (
    <>
      <Dialog open={open} onOpenChange={handleOpenChange}>
        <WizardBody
          key={session.count}
          onLockChange={setLocked}
          icon={<RadioTower />}
          onClose={() => handleOpenChange(false)}
          onFinish={() => onOpenChange(false)}
        />
      </Dialog>
      <ConfirmDialog
        open={confirmClose}
        onOpenChange={setConfirmClose}
        tone="default"
        title={t('wizard.closeConfirm.title')}
        description={t('wizard.closeConfirm.description')}
        confirmLabel={t('wizard.closeConfirm.confirm')}
        cancelLabel={t('wizard.closeConfirm.cancel')}
        onConfirm={() => onOpenChange(false)}
      />
    </>
  )
}
