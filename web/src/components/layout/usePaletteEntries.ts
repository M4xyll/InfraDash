import {
  ArrowRight,
  Container,
  Languages,
  LogOut,
  Monitor,
  Network,
  Plus,
  Radar,
  RadioTower,
  Server,
  SunMoon,
  Tv,
  type LucideIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import { useLogout } from '@/features/auth/api'
import { toSupportedLanguage } from '@/i18n/resources'
import { useFeatures } from '@/lib/hooks/useFeatures'
import { usePermissions } from '@/lib/hooks/usePermission'
import { hasPermission, PERMISSIONS } from '@/lib/permissions'
import { useTheme } from '@/lib/theme/useTheme'

import { useContextCommands } from './commandRegistry'
import { visibleNavGroups } from './navigation'
import { useLanguageChange } from './useLanguageChange'

/** One row of the command palette (static commands; server results are separate). */
export interface PaletteEntry {
  /** Stable, unique across the palette (also the cmdk item value). */
  id: string
  label: string
  icon: LucideIcon
  /** Words the palette search matches (label first). */
  keywords: string[]
  /** Dim text on the right (navigation group). */
  hint?: string
  /** Icon on the right (what a create action creates). */
  trailingIcon?: LucideIcon
  shortcut?: string
  /** Runs after the palette has closed. */
  run: () => void
}

export interface PaletteEntries {
  page: PaletteEntry[]
  navigation: PaletteEntry[]
  actions: PaletteEntry[]
}

/**
 * "Create" shortcuts. Each list page opens its create dialog when the URL
 * carries `?create=1` (feature-team convention, see web/README.md).
 */
const CREATE_ACTIONS: {
  id: string
  to: string
  labelKey: string
  icon: LucideIcon
  permission: string
}[] = [
  {
    id: 'add-server',
    to: '/servers?create=1',
    labelKey: 'layout:palette.actions.addServer',
    icon: Server,
    permission: PERMISSIONS.assetsWrite,
  },
  {
    id: 'add-vm',
    to: '/vms?create=1',
    labelKey: 'layout:palette.actions.addVm',
    icon: Monitor,
    permission: PERMISSIONS.assetsWrite,
  },
  {
    id: 'add-container',
    to: '/containers?create=1',
    labelKey: 'layout:palette.actions.addContainer',
    icon: Container,
    permission: PERMISSIONS.assetsWrite,
  },
  {
    id: 'add-subnet',
    to: '/ipam?create=1',
    labelKey: 'layout:palette.actions.addSubnet',
    icon: Network,
    permission: PERMISSIONS.ipamWrite,
  },
  {
    id: 'add-monitor',
    to: '/monitoring?create=1',
    labelKey: 'layout:palette.actions.addMonitor',
    icon: Radar,
    permission: PERMISSIONS.monitoringWrite,
  },
  {
    id: 'enroll-agent',
    to: '/agents?create=1',
    labelKey: 'layout:palette.actions.enrollAgent',
    icon: RadioTower,
    permission: PERMISSIONS.agentsWrite,
  },
]

/**
 * Builds the palette's static commands for the current user: commands the
 * current page registered, every page they may open, and quick actions.
 */
export function usePaletteEntries(): PaletteEntries {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const permissions = usePermissions()
  const { enabled } = useFeatures()
  const contextCommands = useContextCommands()
  const { resolved, setPreference } = useTheme()
  const logout = useLogout()
  const changeLanguage = useLanguageChange()
  const can = (permission: string) => hasPermission(permissions, permission)
  const go = (to: string) => () => void navigate(to)

  const page = contextCommands.map<PaletteEntry>((c) => ({
    id: `page:${c.id}`,
    label: c.label,
    icon: c.icon ?? ArrowRight,
    keywords: [c.label, ...(c.keywords ?? [])],
    shortcut: c.shortcut,
    run: c.onSelect,
  }))

  const navigation = visibleNavGroups(can, enabled).flatMap((group) =>
    group.items.map<PaletteEntry>((item) => ({
      id: `nav:${item.id}`,
      label: t(item.labelKey),
      icon: item.icon,
      keywords: [t(item.labelKey), t(group.labelKey), item.to],
      hint: t(group.labelKey),
      run: go(item.to),
    })),
  )

  const actions: PaletteEntry[] = CREATE_ACTIONS.filter((a) => can(a.permission)).map((a) => ({
    id: `action:${a.id}`,
    label: t(a.labelKey),
    icon: Plus,
    trailingIcon: a.icon,
    keywords: [t(a.labelKey)],
    run: go(a.to),
  }))
  if (can(PERMISSIONS.overviewRead)) {
    const label = t('layout:palette.actions.openTv')
    actions.push({
      id: 'action:tv',
      label,
      icon: Tv,
      keywords: [label, 'kiosk', 'TV'],
      run: go('/tv'),
    })
  }
  const themeLabel = t('layout:palette.actions.toggleTheme')
  const languageLabel = t('layout:palette.actions.switchLanguage')
  const signOutLabel = t('layout:user.signOut')
  actions.push(
    {
      id: 'action:theme',
      label: themeLabel,
      icon: SunMoon,
      keywords: [themeLabel],
      run: () => setPreference(resolved === 'dark' ? 'light' : 'dark'),
    },
    {
      id: 'action:language',
      label: languageLabel,
      icon: Languages,
      keywords: [languageLabel, 'English', 'Français', 'language', 'langue'],
      run: () => changeLanguage(toSupportedLanguage(i18n.language) === 'fr' ? 'en' : 'fr'),
    },
    {
      id: 'action:sign-out',
      label: signOutLabel,
      icon: LogOut,
      keywords: [signOutLabel],
      run: () =>
        logout.mutate(undefined, { onSettled: () => void navigate('/login', { replace: true }) }),
    },
  )

  return { page, navigation, actions }
}
