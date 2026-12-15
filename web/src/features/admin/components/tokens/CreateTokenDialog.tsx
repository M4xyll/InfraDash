import { useIsMutating } from '@tanstack/react-query'
import { KeyRound } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { CreateTokenResponse, Permission } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent } from '@/components/ui/Dialog'

import { tokenCreateMutationKey } from '../../api'
import { focusFirstField } from '../../lib/focusFirstField'
import type { GrantContext } from '../../hooks/useGrantContext'
import { CreateTokenForm } from './CreateTokenForm'
import { TokenCreatedView } from './TokenCreatedView'

export interface CreateTokenDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  catalog: readonly Permission[] | undefined
  grant: GrantContext
}

/**
 * Creates an API or kiosk token. The secret is shown once, kept only in
 * this component's state and dropped when the dialog closes.
 */
export function CreateTokenDialog({ open, onOpenChange, catalog, grant }: CreateTokenDialogProps) {
  const { t } = useTranslation('admin')
  const formId = useId()
  const [result, setResult] = useState<CreateTokenResponse | null>(null)
  const creating = useIsMutating({ mutationKey: tokenCreateMutationKey }) > 0

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        size="lg"
        icon={<KeyRound />}
        // The secret cannot be shown again: only the explicit button closes that step.
        dismissible={!result}
        onOpenAutoFocus={focusFirstField(formId)}
        // Forget the secret once the closing animation is over.
        onCloseAutoFocus={() => setResult(null)}
        title={result ? t('tokens.created.title') : t('tokens.form.title')}
        description={result ? t('tokens.created.description') : t('tokens.form.description')}
        footer={
          result ? (
            <Button variant="primary" onClick={() => onOpenChange(false)}>
              {t('tokens.created.done')}
            </Button>
          ) : (
            <>
              <Button variant="ghost" onClick={() => onOpenChange(false)}>
                {t('common:actions.cancel')}
              </Button>
              <Button type="submit" form={formId} variant="primary" loading={creating}>
                {t('tokens.form.submit')}
              </Button>
            </>
          )
        }
      >
        {result ? (
          <TokenCreatedView result={result} />
        ) : (
          <CreateTokenForm id={formId} catalog={catalog} grant={grant} onCreated={setResult} />
        )}
      </DialogContent>
    </Dialog>
  )
}
