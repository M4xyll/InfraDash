import type { AllocateAddressRequest } from '@/api/types'
import { zs } from '@/components/forms/schemas'
import { z } from '@/lib/zod'

/** "Allocate IP" form of the asset page (POST /ipam/subnets/{id}/allocate). */
export const allocateSchema = z.object({
  subnet_id: z
    .string()
    .nullable()
    .refine((v) => v !== null && v !== '', 'inventory:validation.subnetRequired'),
  status: z.enum(['assigned', 'reserved']),
  dns_name: zs.optionalString(253),
  description: zs.optionalString(512),
  is_primary: z.boolean(),
})

export type AllocateInput = z.input<typeof allocateSchema>
export type AllocateValues = z.output<typeof allocateSchema>

/** Blank allocation: an assigned address, primary when the asset has none yet. */
export function emptyAllocation(hasPrimary: boolean): AllocateInput {
  return {
    subnet_id: null,
    status: 'assigned',
    dns_name: '',
    description: '',
    is_primary: !hasPrimary,
  }
}

/** Request body bound to the asset. A reservation cannot be the primary address. */
export function toAllocateRequest(assetId: string, v: AllocateValues): AllocateAddressRequest {
  return {
    status: v.status,
    asset_id: assetId,
    dns_name: v.dns_name,
    description: v.description,
    is_primary: v.status === 'assigned' && v.is_primary,
  }
}
