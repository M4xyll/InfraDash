import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { PageHeader } from '@/components/ui/PageHeader'

import { EnergyTabs } from './EnergyTabs'

/** Header shared by the energy pages: module title, page description, actions and tabs. */
export function EnergyPageHeader({
  page,
  description,
  actions,
}: {
  /** Page name for the browser tab ("PDUs"), the module title otherwise. */
  page?: string
  description: ReactNode
  actions?: ReactNode
}) {
  const { t } = useTranslation('energy')
  return (
    <>
      <PageHeader
        title={t('title')}
        documentTitle={page ? `${page} · ${t('title')}` : t('title')}
        description={description}
        actions={actions}
        className="pb-4"
      />
      <EnergyTabs />
    </>
  )
}
