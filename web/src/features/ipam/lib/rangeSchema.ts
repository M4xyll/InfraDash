/**
 * Form to add an owned range to a subnet: zod schema and request mapping.
 * The bounds are validated client-side as IP addresses; belonging to the
 * subnet, the order and the overlap are enforced by the server (409/422).
 */
import type { CreateSubnetRangeRequest } from '@/api/types'
import { zs } from '@/components/forms'
import { isIP } from '@/lib/ip'
import { z } from '@/lib/zod'

export const rangeSchema = z.object({
  first: z
    .string()
    .trim()
    .min(1, 'common:validation.required')
    .refine((v) => isIP(v), 'common:validation.ip'),
  last: z
    .string()
    .trim()
    .min(1, 'common:validation.required')
    .refine((v) => isIP(v), 'common:validation.ip'),
  description: zs.optionalString(2000),
})

export type RangeFormInput = z.infer<typeof rangeSchema>

/** Maps the form to the API body ('' description is omitted). */
export function toCreateRangeRequest(values: RangeFormInput): CreateSubnetRangeRequest {
  return {
    first: values.first,
    last: values.last,
    description: values.description || undefined,
  }
}
