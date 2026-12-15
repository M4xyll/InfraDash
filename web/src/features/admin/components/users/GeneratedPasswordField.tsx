import { Wand2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  useFormContext,
  useWatch,
  type FieldPath,
  type FieldValues,
  type PathValue,
} from 'react-hook-form'

import { FormPasswordField } from '@/components/forms/FormPasswordField'
import { CopyButton } from '@/components/ui/CopyButton'
import { PasswordStrengthMeter } from '@/features/auth/components/PasswordStrengthMeter'

import { generatePassword } from '../../lib/passwordGenerator'

export interface GeneratedPasswordFieldProps<T extends FieldValues> {
  name: FieldPath<T>
  label: string
  /** Username and email of the account: the password must differ from them. */
  identity: readonly string[]
  /** Other fields to keep in sync with a generated value (confirmation). */
  mirror?: FieldPath<T>
  description?: string
}

/**
 * New-password field for administrators: strength meter plus a generator
 * whose result stays visible (with copy) so it can be handed over once.
 */
export function GeneratedPasswordField<T extends FieldValues>({
  name,
  label,
  identity,
  mirror,
  description,
}: GeneratedPasswordFieldProps<T>) {
  const { t } = useTranslation('admin')
  const form = useFormContext<T>()
  const value = useWatch({ control: form.control, name }) as string | undefined
  const [generated, setGenerated] = useState<string | null>(null)

  const generate = () => {
    const pw = generatePassword() as PathValue<T, FieldPath<T>>
    const opts = { shouldDirty: true, shouldTouch: true, shouldValidate: true }
    form.setValue(name, pw, opts)
    if (mirror) form.setValue(mirror, pw, opts)
    setGenerated(pw)
  }

  const showGenerated = generated !== null && generated === value
  return (
    <FormPasswordField<T>
      name={name}
      label={label}
      description={description}
      autoComplete="new-password"
      required
      labelAside={
        <button
          type="button"
          onClick={generate}
          className="inline-flex items-center gap-1 rounded-xs text-xs font-medium text-accent-ink transition-colors hover:text-fg"
        >
          <Wand2 className="size-3.5" aria-hidden />
          {t('users.password.generate')}
        </button>
      }
      below={
        <div className="mt-1 flex flex-col gap-2">
          <PasswordStrengthMeter password={value ?? ''} identity={identity} />
          {showGenerated ? (
            <div className="flex items-center gap-2 rounded-md border border-accent-line bg-accent-soft py-1 pr-1 pl-2.5">
              <span className="text-xs text-fg-subtle">{t('users.password.generated')}</span>
              <code className="min-w-0 flex-1 truncate font-mono text-xs text-fg select-all">
                {generated}
              </code>
              <CopyButton value={generated} size="xs" label={t('users.password.copy')} />
            </div>
          ) : null}
        </div>
      }
    />
  )
}
