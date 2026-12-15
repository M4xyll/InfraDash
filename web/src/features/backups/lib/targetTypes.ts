import {
  Archive,
  Cloud,
  FolderSymlink,
  KeyRound,
  Package,
  Server,
  Share2,
  ShieldCheck,
  type LucideIcon,
} from 'lucide-react'

import type { BackupStatus, BackupTargetType } from '@/api/types'

/** Every backup target type, in form order. */
export const TARGET_TYPES: readonly BackupTargetType[] = [
  'pbs',
  'storage_box',
  's3',
  'nfs',
  'smb',
  'sftp',
  'server',
  'other',
]

/** Icon per target type (labels come from backups:types.<type>). */
export const TARGET_TYPE_ICONS: Record<BackupTargetType, LucideIcon> = {
  pbs: ShieldCheck,
  storage_box: Package,
  s3: Cloud,
  nfs: Share2,
  smb: FolderSymlink,
  sftp: KeyRound,
  server: Server,
  other: Archive,
}

/** Every job status, worst first (filters, report helper). */
export const BACKUP_STATUSES: readonly BackupStatus[] = [
  'failed',
  'warning',
  'running',
  'success',
  'unknown',
]

/** Sort rank of a job status (0 = worst), so sorting by status surfaces failures first. */
export const JOB_STATUS_ORDER = Object.fromEntries(
  BACKUP_STATUSES.map((status, index) => [status, index]),
) as Record<BackupStatus, number>
