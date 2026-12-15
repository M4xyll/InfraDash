import { ArrowLeft, Compass } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { StatusScreen } from '@/components/layout/StatusScreen'
import { Button } from '@/components/ui/Button'
import { useDocumentTitle } from '@/lib/hooks/useDocumentTitle'

/** 404 inside or outside the shell. */
export function NotFoundPage({ fullScreen = false }: { fullScreen?: boolean }) {
  const { t } = useTranslation()
  useDocumentTitle(t('layout:notFound.title'))
  return (
    <StatusScreen
      fullScreen={fullScreen}
      code="404"
      icon={<Compass />}
      title={t('layout:notFound.title')}
      description={t('layout:notFound.description')}
      actions={
        <Button asChild icon={<ArrowLeft />}>
          <Link to="/">{t('layout:notFound.back')}</Link>
        </Button>
      }
    />
  )
}
