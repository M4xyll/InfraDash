import type { ComponentPropsWithRef, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { FormProvider, type FieldValues, type UseFormReturn } from 'react-hook-form'

import { cn } from '@/lib/cn'
import { describeError } from '@/lib/errorMessage'

import { applyApiErrorToForm, type ApplyApiErrorOptions } from './applyApiErrorToForm'

export interface FormProps<TIn extends FieldValues, TOut extends FieldValues> extends Omit<
  ComponentPropsWithRef<'form'>,
  'onSubmit' | 'children'
> {
  form: UseFormReturn<TIn, unknown, TOut>
  /**
   * Receives validated values. Throw (e.g. `await mutation.mutateAsync(v)`)
   * to surface errors: 422 details go to the matching fields, anything else
   * becomes the root error shown by <FormError />.
   */
  onSubmit: (values: TOut) => unknown
  errorOptions?: ApplyApiErrorOptions
  children: ReactNode
}

/** <form> wired to react-hook-form, with API error mapping. */
export function Form<TIn extends FieldValues, TOut extends FieldValues>({
  form,
  onSubmit,
  errorOptions,
  className,
  children,
  ...props
}: FormProps<TIn, TOut>) {
  const { t } = useTranslation()
  const submit = form.handleSubmit(async (values) => {
    try {
      await onSubmit(values)
    } catch (error) {
      if (applyApiErrorToForm(error, form, errorOptions)) return
      const { title, description } = describeError(error, t)
      form.setError('root.server', {
        type: 'server',
        message: description ? `${title} ${description}` : title,
      })
    }
  })
  return (
    <FormProvider {...form}>
      <form
        noValidate
        onSubmit={(e) => {
          form.clearErrors('root')
          void submit(e)
        }}
        className={cn('flex flex-col gap-4', className)}
        {...props}
      >
        {children}
      </form>
    </FormProvider>
  )
}
