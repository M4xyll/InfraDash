import { KeyRound } from 'lucide-react'
import { useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { User } from '@/api/types'
import { Form } from '@/components/forms/Form'
import { FormCheckboxField } from '@/components/forms/FormCheckboxField'
import { FormError } from '@/components/forms/FormError'
import { FormPasswordField } from '@/components/forms/FormPasswordField'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent } from '@/components/ui/Dialog'
import { notify } from '@/components/ui/toast'

import { useResetUserPassword } from '../../api'
import { focusFirstField } from '../../lib/focusFirstField'
import { applyGuardErrorToForm } from '../../lib/guardForm'
import { resetPasswordSchema, type ResetPasswordValues } from '../../lib/schemas'
import { Callout } from '../shared/Callout'
import { GeneratedPasswordField } from './GeneratedPasswordField'

export interface ResetPasswordDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  user: User | null
}

/** Sets a new password for an account (signs it out everywhere). */
export function ResetPasswordDialog({ open, onOpenChange, user }: ResetPasswordDialogProps) {
  const { t } = useTranslation('admin')
  const formId = useId()
  const reset = useResetUserPassword()
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      {user ? (
        <DialogContent
          size="md"
          icon={<KeyRound />}
          onOpenAutoFocus={focusFirstField(formId)}
          title={t('users.resetPassword.title')}
          description={t('users.resetPassword.description', {
            name: user.display_name || user.username,
          })}
          footer={
            <>
              <Button variant="ghost" onClick={() => onOpenChange(false)}>
                {t('common:actions.cancel')}
              </Button>
              <Button type="submit" form={formId} variant="primary" loading={reset.isPending}>
                {t('users.resetPassword.submit')}
              </Button>
            </>
          }
        >
          <ResetPasswordForm
            id={formId}
            user={user}
            onSubmit={async (values) => {
              await reset.mutateAsync({
                id: user.id,
                body: {
                  new_password: values.new_password,
                  must_change_password: values.must_change_password,
                },
              })
              notify.success(
                t('users.resetPassword.toast', { name: user.display_name || user.username }),
              )
              onOpenChange(false)
            }}
          />
        </DialogContent>
      ) : null}
    </Dialog>
  )
}

function ResetPasswordForm({
  id,
  user,
  onSubmit,
}: {
  id: string
  user: User
  onSubmit: (values: ResetPasswordValues) => Promise<void>
}) {
  const { t } = useTranslation('admin')
  const identity = useMemo(() => [user.username, user.email], [user])
  const schema = useMemo(() => resetPasswordSchema(identity), [identity])
  const form = useZodForm(schema, {
    defaultValues: { new_password: '', confirm_password: '', must_change_password: true },
  })
  return (
    <Form
      id={id}
      form={form}
      onSubmit={async (values) => {
        try {
          await onSubmit(values)
        } catch (error) {
          if (!applyGuardErrorToForm(error, form, t)) throw error
        }
      }}
    >
      <Callout>{t('users.resetPassword.sessionsNote')}</Callout>
      <FormError />
      <GeneratedPasswordField<ResetPasswordValues>
        name="new_password"
        mirror="confirm_password"
        label={t('users.resetPassword.newPassword')}
        identity={identity}
      />
      <FormPasswordField<ResetPasswordValues>
        name="confirm_password"
        label={t('users.resetPassword.confirm')}
        autoComplete="new-password"
        required
      />
      <FormCheckboxField<ResetPasswordValues>
        name="must_change_password"
        label={t('users.form.mustChange')}
        description={t('users.form.mustChangeHint')}
      />
    </Form>
  )
}
