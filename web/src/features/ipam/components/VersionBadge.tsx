import { Badge } from '@/components/ui/Badge'

/** "IPv4" / "IPv6" badge (IPv6 tinted so mixed lists scan quickly). */
export function VersionBadge({ version }: { version: 4 | 6 }) {
  return (
    <Badge tone={version === 4 ? 'neutral' : 'maintenance'} mono>
      IPv{version}
    </Badge>
  )
}
