import { useIsMutating } from '@tanstack/react-query'
import { ShieldCheck } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent } from '@/components/ui/Dialog'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'
import { notify } from '@/components/ui/toast'

import { profileMutationKeys } from '../../api'
import { RecoveryCodesView } from './RecoveryCodesView'
import { SetupScanStep } from './SetupScanStep'
import type { TwoFactorSetupFlow } from './useTwoFactorSetupFlow'

/**
 * Enrolment: scan the QR code (or type the key), confirm with a code, then
 * save the recovery codes. The codes step can only be left explicitly, once
 * the user confirmed they stored them.
 */
export function TwoFactorSetupDialog({ flow }: { flow: TwoFactorSetupFlow }) {
  const { t } = useTranslation('profile')
  const formId = useId()
  const [codes, setCodes] = useState<string[] | null>(null)
  const [saved, setSaved] = useState(false)
  const verifying = useIsMutating({ mutationKey: profileMutationKeys.enableTwoFactor }) > 0
  const { setup } = flow

  const finish = () => {
    flow.setOpen(false)
    notify.success(t('twoFactor.setup.enabledToast'))
  }

  const footer = codes ? (
    <Button variant="primary" disabled={!saved} onClick={finish}>
      {t('twoFactor.codes.done')}
    </Button>
  ) : (
    <>
      <Button variant="ghost" onClick={() => flow.setOpen(false)} disabled={verifying}>
        {t('common:actions.cancel')}
      </Button>
      <Button
        type="submit"
        form={formId}
        variant="primary"
        loading={verifying}
        disabled={!setup.data}
      >
        {t('twoFactor.setup.verify')}
      </Button>
    </>
  )

  return (
    <Dialog open={flow.open} onOpenChange={codes || verifying ? undefined : flow.setOpen}>
      <DialogContent
        size="lg"
        icon={<ShieldCheck />}
        dismissible={!codes && !verifying}
        title={codes ? t('twoFactor.codes.title') : t('twoFactor.setup.title')}
        description={codes ? t('twoFactor.codes.description') : t('twoFactor.setup.description')}
        // Forget the codes and the pending secret once the dialog is gone.
        onCloseAutoFocus={() => {
          setCodes(null)
          setSaved(false)
          setup.reset()
        }}
        footer={footer}
      >
        {codes ? (
          <RecoveryCodesView codes={codes} saved={saved} onSavedChange={setSaved} />
        ) : setup.data ? (
          <SetupScanStep
            // A restarted enrolment brings a new secret: start the step afresh.
            key={setup.data.secret}
            id={formId}
            setup={setup.data}
            onEnabled={setCodes}
            onRestart={flow.start}
          />
        ) : setup.error ? (
          <ErrorState error={setup.error} onRetry={flow.start} size="compact" />
        ) : (
          <div aria-busy className="flex flex-col gap-5 sm:flex-row">
            <Skeleton className="mx-auto size-44 rounded-md sm:mx-0 sm:size-40" />
            <div className="flex flex-1 flex-col gap-2.5">
              <Skeleton className="h-4 w-3/4" />
              <Skeleton className="h-4 w-1/2" />
              <Skeleton className="mt-3 h-8 w-full" />
              <Skeleton className="h-3 w-2/3" />
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
