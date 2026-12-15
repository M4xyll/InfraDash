import { useTranslation } from 'react-i18next'

import type { Me } from '@/api/types'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormTextField } from '@/components/forms/FormTextField'
import { zs } from '@/components/forms/schemas'
import { SubmitButton } from '@/components/forms/SubmitButton'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { notify } from '@/components/ui/toast'
import { z } from '@/lib/zod'

import { useUpdateProfile } from '../api'

/** Server limit of display names. */
const DISPLAY_NAME_MAX = 128

const schema = z.object({ display_name: zs.optionalString(DISPLAY_NAME_MAX) })

/** Inline display-name editor; save and cancel appear once the name changed. */
export function DisplayNameForm({ me }: { me: Me }) {
  const { t } = useTranslation('profile')
  const update = useUpdateProfile()
  const form = useZodForm(schema, { defaultValues: { display_name: me.user.display_name } })
  const readOnly = me.auth_method !== 'session'
  return (
    <Form
      form={form}
      onSubmit={async (values) => {
        const saved = await update.mutateAsync({ display_name: values.display_name })
        form.reset({ display_name: saved.user.display_name })
        notify.success(t('account.saved'))
      }}
      className="gap-2"
    >
      <FormError />
      <FormTextField
        name="display_name"
        label={t('account.displayName')}
        description={t('account.displayNameHint')}
        placeholder={me.user.username}
        maxLength={DISPLAY_NAME_MAX}
        autoComplete="name"
        disabled={readOnly}
      />
      {form.formState.isDirty ? (
        <div className="flex justify-end gap-2">
          <Button size="sm" variant="ghost" onClick={() => form.reset()}>
            {t('common:actions.cancel')}
          </Button>
          <SubmitButton size="sm">{t('common:actions.save')}</SubmitButton>
        </div>
      ) : null}
    </Form>
  )
}
