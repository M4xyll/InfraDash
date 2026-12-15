import { ArrowLeft, ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useWatch, type UseFormReturn } from 'react-hook-form'

import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormPasswordField } from '@/components/forms/FormPasswordField'
import { FormTextField } from '@/components/forms/FormTextField'
import { SubmitButton } from '@/components/forms/SubmitButton'
import { Button } from '@/components/ui/Button'

import { PasswordStrengthMeter } from '../components/PasswordStrengthMeter'
import type { SetupAccountValues } from '../schemas'

export interface AccountStepProps {
  form: UseFormReturn<SetupAccountValues, unknown, SetupAccountValues>
  onNext: () => void
  onBack: () => void
}

/** Step 2: the first administrator account. */
export function AccountStep({ form, onNext, onBack }: AccountStepProps) {
  const { t } = useTranslation()
  const [password, username, email] = useWatch({
    control: form.control,
    name: ['password', 'username', 'email'],
  })
  return (
    <Form form={form} onSubmit={onNext}>
      <FormError />
      <FormTextField
        control={form.control}
        name="email"
        type="email"
        label={t('auth:setup.account.email')}
        autoComplete="email"
        spellCheck={false}
        required
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <FormTextField
          control={form.control}
          name="username"
          label={t('auth:setup.account.username')}
          description={t('auth:setup.account.usernameHint')}
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          required
        />
        <FormTextField
          control={form.control}
          name="display_name"
          label={t('auth:setup.account.displayName')}
          description={t('auth:setup.account.displayNameHint')}
          autoComplete="name"
        />
      </div>
      <FormPasswordField
        control={form.control}
        name="password"
        label={t('auth:setup.account.password')}
        autoComplete="new-password"
        required
        below={
          <PasswordStrengthMeter
            password={password}
            identity={[username, email]}
            className="mt-1"
          />
        }
      />
      <FormPasswordField
        control={form.control}
        name="confirm_password"
        label={t('auth:setup.account.confirmPassword')}
        autoComplete="new-password"
        required
      />
      <div className="mt-1 flex gap-2">
        <Button type="button" size="lg" variant="ghost" icon={<ArrowLeft />} onClick={onBack}>
          {t('common:actions.back')}
        </Button>
        <SubmitButton size="lg" iconEnd={<ArrowRight />} className="flex-1">
          {t('auth:setup.continue')}
        </SubmitButton>
      </div>
    </Form>
  )
}
