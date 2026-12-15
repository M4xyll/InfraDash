import { useTranslation } from 'react-i18next'

import type { MitigationMode } from '@/api/types'
import { Badge } from '@/components/ui/Badge'
import type { StatusTone } from '@/lib/status'

/**
 * auto: filtering kicks in on detection (the usual setting); permanent:
 * always filtered; off: the IP is exposed, hence the warning tone.
 */
const TONES: Record<MitigationMode, StatusTone> = {
  auto: 'accent',
  permanent: 'maintenance',
  off: 'degraded',
  unknown: 'unknown',
}

/** Mitigation mode of a protected IP. */
export function MitigationBadge({ mode }: { mode: MitigationMode }) {
  const { t } = useTranslation('ddos')
  const tone = TONES[mode] ?? 'unknown'
  return (
    <Badge tone={tone} dot title={t(`mitigation.${mode}Hint`, { defaultValue: '' }) || undefined}>
      {t(`mitigation.${mode}`, { defaultValue: mode })}
    </Badge>
  )
}
