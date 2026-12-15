import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'

import type { Permission } from '@/api/types'

import { permissionI18nId } from '../../lib/permissionMatrix'

/**
 * Localised names of permission groups and descriptions of permissions. The
 * server's English description is the fallback for keys added later.
 */
export function usePermissionLabels() {
  const { t } = useTranslation('admin')
  const groupLabel = useCallback(
    (group: string) =>
      t(`permissions.groups.${group}`, {
        defaultValue: group.charAt(0).toUpperCase() + group.slice(1),
      }),
    [t],
  )
  const permissionLabel = useCallback(
    (permission: Permission) =>
      t(`permissions.keys.${permissionI18nId(permission.key)}`, {
        defaultValue: permission.description || permission.key,
      }),
    [t],
  )
  return { groupLabel, permissionLabel }
}
