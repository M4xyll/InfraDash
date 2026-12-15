import { Eraser, KeyRound, PencilLine, Undo2 } from 'lucide-react'
import { useController, useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { fieldErrorMessage } from '@/components/forms/fieldError'
import { PasswordInput } from '@/components/forms/PasswordInput'
import { Button } from '@/components/ui/Button'
import { Field } from '@/components/ui/Field'
import { Textarea } from '@/components/ui/Textarea'

import { isSecretConfigured } from '../../schema/secrets'
import type { SchemaContext, SchemaField, SchemaFormValues, SecretMode } from '../../schema/types'

export interface SecretFieldProps {
  field: SchemaField
  ctx: SchemaContext
  multiline?: boolean
  disabled?: boolean
  /**
   * Set while a credential target differs from its stored value (label of
   * that field): the stored secret must be typed again, so it can be neither
   * kept nor removed (see credentialRetarget).
   */
  reenterBecause?: string | null
}

/**
 * Write-only secret. The server never returns values, only which ones are
 * set: a stored secret shows "Configured" with Replace / Remove actions
 * (PATCH: omitted = keep, "" = clear); otherwise a masked input. A stored
 * secret to enter again shows a required input instead, until the changed
 * field is reverted.
 */
export function SecretField({ field, ctx, multiline, disabled, reenterBecause }: SecretFieldProps) {
  const { t } = useTranslation('integrations')
  const { control, setFocus } = useFormContext<SchemaFormValues>()
  const mode = useController({ control, name: `secrets.${field.key}.mode` })
  const {
    field: { ref: valueRef, ...valueBind },
    fieldState: valueState,
  } = useController({ control, name: `secrets.${field.key}.value` })
  const configured = isSecretConfigured(field.key, ctx)
  const reenter = configured && Boolean(reenterBecause)
  const current: SecretMode = mode.field.value
  const error = fieldErrorMessage(valueState.error)

  const setMode = (next: SecretMode) => {
    mode.field.onChange(next)
    if (next !== 'replace') valueBind.onChange('')
    if (next === 'replace') requestAnimationFrame(() => setFocus(`secrets.${field.key}.value`))
  }

  const description = (
    <>
      {field.help ? <span className="block">{field.help}</span> : null}
      {reenter ? (
        <span className="block text-degraded">
          {t('secret.reenterHint', { field: reenterBecause })}
        </span>
      ) : configured && current === 'replace' ? (
        <span className="block">{t('secret.replaceHint')}</span>
      ) : null}
    </>
  )

  if (configured && !reenter && current !== 'replace') {
    const clearing = current === 'clear'
    return (
      <Field label={field.label} required={field.required} error={error}>
        <div
          className="flex min-h-8 flex-wrap items-center gap-2 rounded-md border border-line bg-surface-inset py-1 pr-1 pl-2.5"
          role="group"
          aria-label={field.label}
        >
          <KeyRound
            className={clearing ? 'size-4 text-down' : 'size-4 text-fg-subtle'}
            aria-hidden
          />
          <span className="min-w-0 flex-1 text-sm">
            {clearing ? (
              <span className="text-down">{t('secret.willClear')}</span>
            ) : (
              <span className="flex items-center gap-2 text-fg-muted">
                <span aria-hidden className="font-mono tracking-widest text-fg-faint">
                  ••••••••
                </span>
                {t('secret.configured')}
              </span>
            )}
          </span>
          {clearing ? (
            <Button size="xs" variant="ghost" icon={<Undo2 />} onClick={() => setMode('keep')}>
              {t('secret.undo')}
            </Button>
          ) : (
            <>
              <Button
                size="xs"
                variant="secondary"
                icon={<PencilLine />}
                disabled={disabled}
                onClick={() => setMode('replace')}
              >
                {t('secret.replace')}
              </Button>
              {!field.required ? (
                <Button
                  size="xs"
                  variant="ghost"
                  icon={<Eraser />}
                  disabled={disabled}
                  onClick={() => setMode('clear')}
                >
                  {t('secret.clear')}
                </Button>
              ) : null}
            </>
          )}
        </div>
      </Field>
    )
  }

  const input = multiline ? (
    <Textarea
      ref={valueRef}
      name={valueBind.name}
      value={valueBind.value}
      onChange={valueBind.onChange}
      onBlur={valueBind.onBlur}
      placeholder={field.placeholder}
      disabled={disabled}
      rows={4}
      mono
      spellCheck={false}
      autoComplete="off"
    />
  ) : (
    <PasswordInput
      ref={valueRef}
      name={valueBind.name}
      value={valueBind.value}
      onChange={valueBind.onChange}
      onBlur={valueBind.onBlur}
      placeholder={field.placeholder ?? (configured ? t('secret.newValue') : undefined)}
      disabled={disabled}
      autoComplete="new-password"
      mono
    />
  )

  return (
    <Field
      label={field.label}
      required={field.required || reenter}
      description={field.help || configured ? description : undefined}
      error={error}
      labelAside={
        configured && !reenter ? (
          <button
            type="button"
            onClick={() => setMode('keep')}
            className="rounded-xs text-xs text-fg-subtle underline-offset-2 hover:text-fg hover:underline"
          >
            {t('secret.keepCurrent')}
          </button>
        ) : undefined
      }
    >
      {input}
    </Field>
  )
}
