import { Eraser, KeyRound, PencilLine, Undo2 } from 'lucide-react'
import type { ReactNode } from 'react'
import { useController, useFormContext, type FieldValues, type Path } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { fieldErrorMessage } from '@/components/forms/fieldError'
import { PasswordInput } from '@/components/forms/PasswordInput'
import { Button } from '@/components/ui/Button'
import { Field } from '@/components/ui/Field'

import type { SecretContext, SecretMode } from '../lib/secrets'

export interface SecretFieldProps {
  /** Path of the secret's `{ mode, value }` in the form (e.g. "secrets.password"). */
  name: string
  label: ReactNode
  ctx: SecretContext
  /** Required secrets can be replaced but not removed. */
  required?: boolean
  description?: ReactNode
  /** Shown while the stored value must be typed again (host or URL changed). */
  reenterHint?: ReactNode
  disabled?: boolean
  placeholder?: string
}

/**
 * Write-only secret. The server never returns values, only which ones are
 * set: a stored secret shows "Set" with Replace (and Remove for optional
 * ones); otherwise a masked input. While the credentials would go to a new
 * destination the stored value must be typed again: the input is shown and
 * required until the destination is reverted.
 */
export function SecretField({
  name,
  label,
  ctx,
  required = false,
  description,
  reenterHint,
  disabled,
  placeholder,
}: SecretFieldProps) {
  const { t } = useTranslation('energy')
  const { control, setFocus } = useFormContext<FieldValues>()
  const modePath: Path<FieldValues> = `${name}.mode`
  const valuePath: Path<FieldValues> = `${name}.value`
  const mode = useController({ control, name: modePath })
  const {
    field: { ref, ...value },
    fieldState,
  } = useController({ control, name: valuePath })
  const current = mode.field.value as SecretMode
  const reenter = ctx.stored && Boolean(ctx.reenter)
  const error = fieldErrorMessage(fieldState.error)

  const setMode = (next: SecretMode) => {
    mode.field.onChange(next)
    if (next !== 'replace') value.onChange('')
    if (next === 'replace') requestAnimationFrame(() => setFocus(valuePath))
  }

  if (ctx.stored && !reenter && current !== 'replace') {
    const clearing = current === 'clear'
    return (
      <Field label={label} required={required} error={error} description={description}>
        <div
          className="flex min-h-8 flex-wrap items-center gap-2 rounded-md border border-line bg-surface-inset py-1 pr-1 pl-2.5"
          role="group"
          aria-label={typeof label === 'string' ? label : undefined}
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
                {t('secret.set')}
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
              {!required ? (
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

  const hint = reenter ? (
    <span className="block text-degraded">{reenterHint ?? t('secret.reenterHint')}</span>
  ) : ctx.stored ? (
    <span className="block">{t('secret.replaceHint')}</span>
  ) : null

  return (
    <Field
      label={label}
      required={required || reenter}
      description={
        description || hint ? (
          <>
            {description ? <span className="block">{description}</span> : null}
            {hint}
          </>
        ) : undefined
      }
      error={error}
      labelAside={
        ctx.stored && !reenter ? (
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
      <PasswordInput
        ref={ref}
        name={value.name}
        value={(value.value as string | undefined) ?? ''}
        onChange={value.onChange}
        onBlur={value.onBlur}
        placeholder={placeholder ?? (ctx.stored ? t('secret.newValue') : undefined)}
        disabled={disabled}
        autoComplete="new-password"
        mono
      />
    </Field>
  )
}
