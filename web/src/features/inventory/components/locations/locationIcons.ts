import {
  Briefcase,
  Building2,
  Cloud,
  House,
  MapPin,
  Warehouse,
  type LucideIcon,
} from 'lucide-react'

import type { LocationKind } from '@/api/types'

/** Icon of each location kind. */
export const LOCATION_ICONS: Record<LocationKind, LucideIcon> = {
  datacenter: Building2,
  colocation: Warehouse,
  cloud: Cloud,
  office: Briefcase,
  homelab: House,
  other: MapPin,
}
