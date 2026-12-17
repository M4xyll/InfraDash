import { CircuitBoard, Cpu, PlugZap, SlidersHorizontal, type LucideIcon } from 'lucide-react'

import type { EnergySourceType } from '@/api/types'

/** Icon of each power source type (labels: `energy:sourceTypes.<type>`). */
export const SOURCE_TYPE_ICONS: Record<EnergySourceType, LucideIcon> = {
  redfish: CircuitBoard,
  ipmi: Cpu,
  pdu: PlugZap,
  manual: SlidersHorizontal,
}
