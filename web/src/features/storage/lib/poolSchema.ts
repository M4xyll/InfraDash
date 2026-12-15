/**
 * Storage pool and allocation forms: zod schemas, defaults and request
 * mapping. Discovered pools only accept `location_id` and `notes` (the API
 * answers 422 for anything else), so their update body is trimmed here.
 */
import type {
  CreateAllocationRequest,
  CreatePoolRequest,
  StorageAllocation,
  StoragePool,
  UpdateAllocationRequest,
  UpdatePoolRequest,
} from '@/api/types'
import { zs } from '@/components/forms'
import { z } from '@/lib/zod'

import { isDiscovered } from './poolTypes'

const bytes = (required: boolean) =>
  zs
    .nullableNumber({ min: 0, int: true })
    .refine((v) => !required || v !== null, 'common:validation.required')

export const poolSchema = z
  .object({
    name: zs.requiredString(128),
    type: z.enum([
      'local',
      'dir',
      'lvm',
      'lvm-thin',
      'zfs',
      'ceph',
      'nfs',
      'cifs',
      'iscsi',
      'btrfs',
      'san',
      'nas',
      'pbs',
      'other',
    ]),
    asset_id: zs.nullableId(),
    location_id: zs.nullableId(),
    total_bytes: bytes(true),
    used_bytes: bytes(false),
    shared: z.boolean(),
    enabled: z.boolean(),
    content: z.array(z.string()).max(16, 'common:validation.tooMany'),
    notes: zs.optionalString(4000),
  })
  .superRefine((v, ctx) => {
    if (v.total_bytes !== null && v.used_bytes !== null && v.used_bytes > v.total_bytes) {
      ctx.addIssue({
        code: 'custom',
        path: ['used_bytes'],
        message: 'storage:form.errors.usedAboveTotal',
      })
    }
  })

export type PoolFormInput = z.input<typeof poolSchema>
export type PoolFormValues = z.output<typeof poolSchema>

/** Form values for a new pool, or for editing `pool`. */
export function poolDefaults(pool?: StoragePool | null): PoolFormInput {
  return {
    name: pool?.name ?? '',
    type: pool?.type ?? 'local',
    asset_id: pool?.asset?.id ?? null,
    location_id: pool?.location?.id ?? null,
    total_bytes: pool ? pool.total_bytes : null,
    used_bytes: pool ? pool.used_bytes : null,
    shared: pool?.shared ?? false,
    enabled: pool?.enabled ?? true,
    content: [...(pool?.content ?? [])],
    notes: pool?.notes ?? '',
  }
}

/** `POST /storage/pools` body. */
export function toCreatePoolRequest(v: PoolFormValues): CreatePoolRequest {
  return {
    name: v.name,
    type: v.type,
    asset_id: v.asset_id,
    location_id: v.location_id,
    total_bytes: v.total_bytes ?? 0,
    used_bytes: v.used_bytes ?? 0,
    shared: v.shared,
    enabled: v.enabled,
    content: v.content,
    notes: v.notes,
  }
}

/**
 * `PATCH /storage/pools/{id}` body; discovered pools send only what the API
 * accepts. `location` may be inherited from the pool's asset, so location_id
 * is sent only when the user changed it (sending it back would pin it).
 */
export function toUpdatePoolRequest(v: PoolFormValues, pool: StoragePool): UpdatePoolRequest {
  const body: UpdatePoolRequest = isDiscovered(pool)
    ? { location_id: v.location_id, notes: v.notes }
    : toCreatePoolRequest(v)
  if (v.location_id === (pool.location?.id ?? null)) delete body.location_id
  return body
}

export const allocationSchema = z.object({
  asset_id: zs.nullableId(),
  name: zs.optionalString(255),
  size_bytes: bytes(true),
  notes: zs.optionalString(4000),
})

export type AllocationFormInput = z.input<typeof allocationSchema>
export type AllocationFormValues = z.output<typeof allocationSchema>

/** Form values for a new allocation, or for editing `allocation`. */
export function allocationDefaults(allocation?: StorageAllocation | null): AllocationFormInput {
  return {
    asset_id: allocation?.asset?.id ?? null,
    name: allocation?.name ?? '',
    size_bytes: allocation ? allocation.size_bytes : null,
    notes: allocation?.notes ?? '',
  }
}

/** `POST /storage/allocations` body. */
export function toCreateAllocationRequest(
  poolId: string,
  v: AllocationFormValues,
): CreateAllocationRequest {
  return { pool_id: poolId, ...toUpdateAllocationRequest(v), size_bytes: v.size_bytes ?? 0 }
}

/** `PATCH /storage/allocations/{id}` body. */
export function toUpdateAllocationRequest(v: AllocationFormValues): UpdateAllocationRequest {
  return { asset_id: v.asset_id, name: v.name, size_bytes: v.size_bytes ?? 0, notes: v.notes }
}
