import { HardDrive } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { AssetFilesystem } from '@/api/types'
import { UsageBar } from '@/components/data/UsageBar'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'

/** Mounted filesystems with their usage, fullest first. */
export function FilesystemsCard({ filesystems }: { filesystems: readonly AssetFilesystem[] }) {
  const { t } = useTranslation('inventory')
  const sorted = useMemo(
    () =>
      [...filesystems].sort(
        (a, b) =>
          b.used_bytes / Math.max(1, b.total_bytes) - a.used_bytes / Math.max(1, a.total_bytes),
      ),
    [filesystems],
  )
  return (
    <Card>
      <CardHeader icon={<HardDrive />} title={t('overview.filesystems')} />
      <CardBody>
        <ul className="grid grid-cols-1 gap-x-6 gap-y-4 md:grid-cols-2">
          {sorted.map((fs) => (
            <li key={fs.mountpoint} className="flex min-w-0 flex-col gap-1">
              <UsageBar
                used={fs.used_bytes}
                total={fs.total_bytes}
                label={<span className="font-mono text-[0.78rem] text-fg">{fs.mountpoint}</span>}
              />
              <span className="truncate font-mono text-2xs text-fg-subtle">
                {[fs.device, fs.fstype].filter(Boolean).join(' · ')}
              </span>
            </li>
          ))}
        </ul>
      </CardBody>
    </Card>
  )
}
