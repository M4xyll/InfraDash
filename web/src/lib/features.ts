import type { PublicSettings } from '@/api/types'

/**
 * Optional modules an administrator switches on or off (`features.*`
 * public settings, docs/api.md §2 "Optional modules"). A module that is off
 * keeps its data; the UI hides its pages, tabs and widgets.
 */
export const FEATURES = ['backups', 'ddos', 'energy'] as const

export type Feature = (typeof FEATURES)[number]

/** Server defaults: modules that existed before switches stay on after an upgrade. */
export const FEATURE_DEFAULTS: Record<Feature, boolean> = {
  backups: true,
  ddos: true,
  energy: false,
}

/** Whether `feature` is on; the server default applies while settings are unknown. */
export function isFeatureEnabled(
  settings: Pick<PublicSettings, `features.${Feature}`> | null | undefined,
  feature: Feature,
): boolean {
  return settings?.[`features.${feature}`] ?? FEATURE_DEFAULTS[feature]
}
