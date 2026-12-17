import { ArrowLeft, PackageX, Settings } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { StatusScreen } from '@/components/layout/StatusScreen'
import { Button } from '@/components/ui/Button'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

/** Shown on the pages of an optional module that is switched off. */
export function ModuleDisabledScreen() {
  const { t } = useTranslation()
  const canConfigure = usePermission(PERMISSIONS.settingsWrite)
  return (
    <StatusScreen
      icon={<PackageX />}
      title={t('layout:moduleDisabled.title')}
      description={
        canConfigure
          ? t('layout:moduleDisabled.descriptionAdmin')
          : t('layout:moduleDisabled.description')
      }
      actions={
        <>
          <Button asChild icon={<ArrowLeft />}>
            <Link to="/">{t('layout:forbidden.back')}</Link>
          </Button>
          {canConfigure ? (
            <Button asChild variant="primary" icon={<Settings />}>
              <Link to="/settings#modules">{t('layout:moduleDisabled.settings')}</Link>
            </Button>
          ) : null}
        </>
      }
    />
  )
}
