import { z } from '@/lib/zod'

/** Longest layout name accepted by the form. */
export const LAYOUT_NAME_MAX = 128

/** Layout name form ("Save as new layout", "Rename"). Messages are i18n keys. */
export const layoutNameSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, 'common:validation.required')
    .max(LAYOUT_NAME_MAX, 'common:validation.tooLong'),
  is_default: z.boolean(),
})

export type LayoutNameValues = z.output<typeof layoutNameSchema>
