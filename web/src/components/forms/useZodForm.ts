import { zodResolver } from '@hookform/resolvers/zod'
import { useForm, type FieldValues, type UseFormProps, type UseFormReturn } from 'react-hook-form'

import type { z } from '@/lib/zod'

/**
 * react-hook-form bound to a zod schema. Input type = what the fields hold,
 * output type = what `onSubmit` receives (after zod transforms/defaults).
 *
 *   const form = useZodForm(schema, { defaultValues: { name: '' } })
 */
export function useZodForm<S extends z.ZodType<FieldValues, FieldValues>>(
  schema: S,
  props: Omit<UseFormProps<z.input<S>, unknown, z.output<S>>, 'resolver'> = {},
): UseFormReturn<z.input<S>, unknown, z.output<S>> {
  return useForm<z.input<S>, unknown, z.output<S>>({
    mode: 'onTouched',
    ...props,
    resolver: zodResolver(schema),
  })
}
