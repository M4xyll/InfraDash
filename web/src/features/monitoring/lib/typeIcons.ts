import { Cable, Globe, Radar, type LucideIcon } from 'lucide-react'

import type { MonitorType } from '@/api/types'

/** Icon of each check type (badge, form, detail header, pickers). */
export const MONITOR_TYPE_ICONS: Record<MonitorType, LucideIcon> = {
  icmp: Radar,
  tcp: Cable,
  http: Globe,
}
