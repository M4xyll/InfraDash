import { ShieldOff } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormPasswordField } from '@/components/forms/FormPasswordField'
import { FormTextField } from '@/components/forms/FormTextField'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent } from '@/components/ui/Dialog'
import { notify } from '@/components/ui/toast'
import { focusFirstField } from '@/features/admin/lib/focusFirstField'
import { z } from '@/lib/zod'

import { useDisableTwoFactor } from '../../api'
import { applyAuthErrorToForm } from '../../lib/authErrors'

/** Recovery codes are longer than TOTP codes, with an optional dash. */
const CODE_MAX = 32

const schema = z.object({
  password: z.string().min(1, 'common:validation.required'),
  code: z
    .string()
    .trim()
    .min(1, 'common:validation.required')
    .max(CODE_MAX, 'common:validation.tooLong'),
})
type Values = z.input<typeof schema>

export interface DisableTwoFactorDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Turns two-factor authentication off: needs the password and a current code. */
export function DisableTwoFactorDialog({ open, onOpenChange }: DisableTwoFactorDialogProps) {
  const { t } = useTranslation('profile')
  const formId = useId()
  const disable = useDisableTwoFactor()
  return (
    <Dialog open={open} onOpenChange={disable.isPending ? undefined : onOpenChange}>
      <DialogContent
        size="md"
        icon={<ShieldOff />}
        onOpenAutoFocus={focusFirstField(formId)}
        title={t('twoFactor.disableDialog.title')}
        description={t('twoFactor.disableDialog.description')}
        footer={
          <>
            <Button
              variant="ghost"
              onClick={() => onOpenChange(false)}
              disabled={disable.isPending}
            >
              {t('common:actions.cancel')}
            </Button>
            <Button type="submit" form={formId} variant="danger" loading={disable.isPending}>
              {t('twoFactor.disableDialog.submit')}
            </Button>
          </>
        }
      >
        <DisableForm
          id={formId}
          onSubmit={async (values) => {
            await disable.mutateAsync(values)
            notify.success(t('twoFactor.disableDialog.toast'))
            onOpenChange(false)
          }}
        />
      </DialogContent>
    </Dialog>
  )
}

function DisableForm({ id, onSubmit }: { id: string; onSubmit: (v: Values) => Promise<void> }) {
  const { t } = useTranslation('profile')
  const form = useZodForm(schema, { defaultValues: { password: '', code: '' } })
  return (
    <Form
      id={id}
      form={form}
      onSubmit={async (values) => {
        try {
          await onSubmit(values)
        } catch (error) {
          if (!applyAuthErrorToForm(error, form)) throw error
        }
      }}
    >
      <p className="text-sm text-fg-subtle">{t('twoFactor.disableDialog.policyNote')}</p>
      <FormError />
      <FormPasswordField<Values>
        name="password"
        label={t('twoFactor.disableDialog.password')}
        autoComplete="current-password"
        required
      />
      <FormTextField<Values>
        name="code"
        label={t('twoFactor.disableDialog.code')}
        description={t('twoFactor.disableDialog.codeHint')}
        autoComplete="one-time-code"
        spellCheck={false}
        maxLength={CODE_MAX}
        mono
        required
      />
    </Form>
  )
}
