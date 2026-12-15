/**
 * Backup target and job forms: zod schemas, defaults and request mapping.
 * A target whose capacity comes from an agent must name the asset and the
 * filesystem to read (the database enforces the same rule).
 */
import type {
  BackupJob,
  BackupTarget,
  CreateBackupJobRequest,
  CreateBackupTargetRequest,
  UpdateBackupTargetRequest,
} from '@/api/types'
import { zs } from '@/components/forms'
import { z } from '@/lib/zod'

/** `user:password@` inside a URL: endpoints are informational and must never hold secrets. */
const CREDENTIALS_RE = /^[a-z][a-z0-9+.-]*:\/\/[^/\s@]+:[^/\s@]*@/i

export const targetSchema = z
  .object({
    name: zs.requiredString(128),
    type: z.enum(['pbs', 'storage_box', 's3', 'nfs', 'smb', 'sftp', 'server', 'other']),
    provider: zs.optionalString(128),
    endpoint: zs
      .optionalString(512)
      .refine((v) => !CREDENTIALS_RE.test(v), 'backups:targetForm.errors.credentials'),
    location_id: zs.nullableId(),
    capacity_source: z.enum(['manual', 'agent']),
    asset_id: zs.nullableId(),
    mountpoint: zs.optionalString(512),
    total_bytes: zs.nullableNumber({ min: 0, int: true }),
    used_bytes: zs.nullableNumber({ min: 0, int: true }),
    warn_threshold_pct: zs
      .nullableNumber({ min: 1, max: 100, int: true })
      .refine((v) => v !== null, 'common:validation.required'),
    notes: zs.optionalString(4000),
  })
  .superRefine((v, ctx) => {
    if (v.capacity_source === 'agent') {
      if (!v.asset_id) {
        ctx.addIssue({
          code: 'custom',
          path: ['asset_id'],
          message: 'backups:targetForm.errors.assetRequired',
        })
      }
      if (!v.mountpoint) {
        ctx.addIssue({
          code: 'custom',
          path: ['mountpoint'],
          message: 'backups:targetForm.errors.mountpointRequired',
        })
      }
    } else {
      if (v.total_bytes === null) {
        ctx.addIssue({
          code: 'custom',
          path: ['total_bytes'],
          message: 'common:validation.required',
        })
      }
      if (v.total_bytes !== null && v.used_bytes !== null && v.used_bytes > v.total_bytes) {
        ctx.addIssue({
          code: 'custom',
          path: ['used_bytes'],
          message: 'backups:targetForm.errors.usedAboveTotal',
        })
      }
    }
  })

export type TargetFormInput = z.input<typeof targetSchema>
export type TargetFormValues = z.output<typeof targetSchema>

/** Form values for a new target, or for editing `target`. */
export function targetDefaults(target?: BackupTarget | null): TargetFormInput {
  return {
    name: target?.name ?? '',
    type: target?.type ?? 'pbs',
    provider: target?.provider ?? '',
    endpoint: target?.endpoint ?? '',
    location_id: target?.location?.id ?? null,
    capacity_source: target?.capacity_source ?? 'manual',
    asset_id: target?.asset?.id ?? null,
    mountpoint: target?.mountpoint ?? '',
    total_bytes: target ? target.total_bytes : null,
    used_bytes: target ? target.used_bytes : null,
    warn_threshold_pct: target?.warn_threshold_pct ?? 85,
    notes: target?.notes ?? '',
  }
}

/**
 * `POST /backups/targets` (and PATCH) body. With an agent, the capacity is
 * read from the filesystem, so totals are not sent; a manual target has no
 * mountpoint.
 */
export function toTargetRequest(v: TargetFormValues): CreateBackupTargetRequest {
  const base: CreateBackupTargetRequest = {
    name: v.name,
    type: v.type,
    provider: v.provider,
    endpoint: v.endpoint,
    location_id: v.location_id,
    capacity_source: v.capacity_source,
    asset_id: v.asset_id,
    warn_threshold_pct: v.warn_threshold_pct ?? 85,
    notes: v.notes,
  }
  if (v.capacity_source === 'agent') return { ...base, mountpoint: v.mountpoint }
  return { ...base, mountpoint: '', total_bytes: v.total_bytes ?? 0, used_bytes: v.used_bytes ?? 0 }
}

/**
 * `PATCH /backups/targets/{id}` body. `location` may be inherited from the
 * target's asset, so location_id is sent only when the user changed it
 * (sending it back would pin it).
 */
export function toUpdateTargetRequest(
  v: TargetFormValues,
  target: BackupTarget,
): UpdateBackupTargetRequest {
  const body: UpdateBackupTargetRequest = toTargetRequest(v)
  if (v.location_id === (target.location?.id ?? null)) delete body.location_id
  return body
}

export const jobSchema = z.object({
  name: zs.requiredString(128),
  target_id: z.string().min(1, 'common:validation.required'),
  asset_id: zs.nullableId(),
  schedule: zs.optionalString(128),
  retention: zs.optionalString(128),
  enabled: z.boolean(),
  notes: zs.optionalString(4000),
})

export type JobFormInput = z.input<typeof jobSchema>
export type JobFormValues = z.output<typeof jobSchema>

/** Form values for a new job (optionally on `targetId`), or for editing `job`. */
export function jobDefaults(job?: BackupJob | null, targetId?: string): JobFormInput {
  return {
    name: job?.name ?? '',
    target_id: job?.target.id ?? targetId ?? '',
    asset_id: job?.asset?.id ?? null,
    schedule: job?.schedule ?? '',
    retention: job?.retention ?? '',
    enabled: job?.enabled ?? true,
    notes: job?.notes ?? '',
  }
}

/** `POST /backups/jobs` (and PATCH) body. */
export function toJobRequest(v: JobFormValues): CreateBackupJobRequest {
  return {
    name: v.name,
    target_id: v.target_id,
    asset_id: v.asset_id,
    schedule: v.schedule,
    retention: v.retention,
    enabled: v.enabled,
    notes: v.notes,
  }
}
