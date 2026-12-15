import { KeyRound, LogOut } from 'lucide-react'
import { useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useWatch } from 'react-hook-form'
import { useNavigate } from 'react-router'

import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormPasswordField } from '@/components/forms/FormPasswordField'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent } from '@/components/ui/Dialog'
import { notify } from '@/components/ui/toast'

import { useChangePassword, useLogout, useMe } from '../api'
import { changePasswordSchema } from '../schemas'
import { PasswordStrengthMeter } from './PasswordStrengthMeter'

export interface ChangePasswordDialogProps {
  open: boolean
  onOpenChange?: (open: boolean) => void
  /**
   * Blocking mode for `must_change_password`: cannot be dismissed, offers
   * "Sign out" instead of "Cancel".
   */
  blocking?: boolean
}

/** Change the signed-in user's password (POST /auth/password). */
export function ChangePasswordDialog({
  open,
  onOpenChange,
  blocking = false,
}: ChangePasswordDialogProps) {
  const { t } = useTranslation()
  return (
    <Dialog open={open} onOpenChange={blocking ? undefined : onOpenChange}>
      <ChangePasswordContent
        blocking={blocking}
        onDone={() => onOpenChange?.(false)}
        title={t(blocking ? 'auth:changePassword.requiredTitle' : 'auth:changePassword.title')}
      />
    </Dialog>
  )
}

function ChangePasswordContent({
  blocking,
  onDone,
  title,
}: {
  blocking: boolean
  onDone: () => void
  title: string
}) {
  const { t } = useTranslation()
  const formId = useId()
  const navigate = useNavigate()
  const { data: me } = useMe()
  const identity = useMemo(() => (me ? [me.user.username, me.user.email] : []), [me])
  const schema = useMemo(() => changePasswordSchema(identity), [identity])
  const form = useZodForm(schema, {
    defaultValues: { current_password: '', new_password: '', confirm_password: '' },
  })
  const newPassword = useWatch({ control: form.control, name: 'new_password' })
  const change = useChangePassword()
  const logout = useLogout()

  return (
    <DialogContent
      title={title}
      description={t(
        blocking ? 'auth:changePassword.requiredDescription' : 'auth:changePassword.description',
      )}
      icon={<KeyRound />}
      dismissible={!blocking}
      size="md"
      onOpenAutoFocus={(e) => {
        e.preventDefault()
        form.setFocus('current_password')
      }}
      onCloseAutoFocus={() => form.reset()}
      footer={
        <>
          {blocking ? (
            <Button
              variant="ghost"
              icon={<LogOut />}
              className="sm:mr-auto"
              loading={logout.isPending}
              onClick={() =>
                logout.mutate(undefined, {
                  onSettled: () => void navigate('/login', { replace: true }),
                })
              }
            >
              {t('layout:user.signOut')}
            </Button>
          ) : (
            <Button variant="ghost" onClick={onDone}>
              {t('common:actions.cancel')}
            </Button>
          )}
          <Button
            type="submit"
            form={formId}
            variant="primary"
            loading={form.formState.isSubmitting}
          >
            {t('auth:changePassword.submit')}
          </Button>
        </>
      }
    >
      <Form
        id={formId}
        form={form}
        onSubmit={async (values) => {
          await change.mutateAsync({
            current_password: values.current_password,
            new_password: values.new_password,
          })
          notify.success(t('auth:changePassword.success'), t('auth:changePassword.successDetail'))
          onDone()
        }}
      >
        <FormError />
        <FormPasswordField
          control={form.control}
          name="current_password"
          label={t('auth:changePassword.current')}
          autoComplete="current-password"
          required
        />
        <FormPasswordField
          control={form.control}
          name="new_password"
          label={t('auth:changePassword.new')}
          autoComplete="new-password"
          required
          below={
            <PasswordStrengthMeter password={newPassword} identity={identity} className="mt-1" />
          }
        />
        <FormPasswordField
          control={form.control}
          name="confirm_password"
          label={t('auth:changePassword.confirm')}
          autoComplete="new-password"
          required
        />
      </Form>
    </DialogContent>
  )
}
