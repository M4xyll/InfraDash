import { ArrowLeft, ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { StatusScreen } from '@/components/layout/StatusScreen'
import { Button } from '@/components/ui/Button'

/** 403 page shown when a route requires a permission the user lacks. */
export function ForbiddenScreen() {
  const { t } = useTranslation()
  return (
    <StatusScreen
      code="403"
      icon={<ShieldAlert />}
      title={t('layout:forbidden.title')}
      description={t('layout:forbidden.description')}
      actions={
        <Button asChild icon={<ArrowLeft />}>
          <Link to="/">{t('layout:forbidden.back')}</Link>
        </Button>
      }
    />
  )
}
