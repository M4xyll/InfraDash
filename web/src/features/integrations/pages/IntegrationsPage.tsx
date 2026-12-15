import { Plus } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Integration, IntegrationType } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { ErrorState } from '@/components/ui/ErrorState'
import { PageHeader } from '@/components/ui/PageHeader'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { Sheet } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useDeleteIntegration, useIntegrations, useToggleIntegration } from '../api'
import { IntegrationCatalog } from '../components/IntegrationCatalog'
import { IntegrationCheckDialog, type CheckKind } from '../components/IntegrationCheckDialog'
import { IntegrationList } from '../components/IntegrationList'
import { IntegrationSheetBody } from '../components/IntegrationSheet'
import { TypePickerDialog } from '../components/TypePickerDialog'
import { useCreateParam } from '../hooks/useCreateParam'
import { useLocalizedTypes } from '../hooks/useLocalizedTypes'
import { countByType } from '../lib/catalog'

interface SheetTarget {
  type: string
  integrationId: string | null
}

/** `/integrations`: configured integrations and the catalogue of available types. */
export function IntegrationsPage() {
  const { t } = useTranslation('integrations')
  const canWrite = usePermission(PERMISSIONS.integrationsWrite)
  const { query: typesQuery, types } = useLocalizedTypes()
  const list = useIntegrations()
  const toggle = useToggleIntegration()
  const remove = useDeleteIntegration()
  const [pickerOpen, setPickerOpen] = useCreateParam()
  const [sheet, setSheet] = useState<SheetTarget | null>(null)
  const [sheetOpen, setSheetOpen] = useState(false)
  const [check, setCheck] = useState<{ integration: Integration; kind: CheckKind } | null>(null)
  const [deleting, setDeleting] = useState<Integration | null>(null)

  const typeById = useMemo(() => new Map((types ?? []).map((ty) => [ty.type, ty])), [types])
  const counts = useMemo(() => countByType(list.data ?? []), [list.data])
  const sheetType = sheet ? typeById.get(sheet.type) : undefined
  const sheetIntegration = sheet?.integrationId
    ? (list.data?.find((i) => i.id === sheet.integrationId) ?? null)
    : null

  const openSheet = (target: SheetTarget) => {
    setSheet(target)
    setSheetOpen(true)
  }
  const openIntegration = (integration: Integration) => {
    if (!typeById.has(integration.type)) {
      notify.error(t('toast.unknownType', { type: integration.type }))
      return
    }
    openSheet({ type: integration.type, integrationId: integration.id })
  }
  const startCreate = (type: IntegrationType) => {
    setPickerOpen(false)
    openSheet({ type: type.type, integrationId: null })
  }

  return (
    <>
      <PageHeader
        title={t('integrations.title')}
        description={t('integrations.description')}
        actions={
          canWrite ? (
            <Button variant="primary" icon={<Plus />} onClick={() => setPickerOpen(true)}>
              {t('actions.add')}
            </Button>
          ) : null
        }
      />

      <section aria-labelledby="configured-title" className="mb-8">
        <SectionHeader
          title={<span id="configured-title">{t('list.title')}</span>}
          description={t('list.description')}
        />
        {list.error ? (
          <div className="panel">
            <ErrorState error={list.error} onRetry={() => void list.refetch()} size="compact" />
          </div>
        ) : (
          <IntegrationList
            integrations={list.data}
            loading={list.isPending}
            typeById={typeById}
            canWrite={canWrite}
            onOpen={openIntegration}
            onToggle={(integration, enabled) =>
              toggle.mutate(
                { id: integration.id, enabled },
                {
                  onSuccess: () =>
                    notify.success(
                      enabled
                        ? t('toast.enabled', { name: integration.name })
                        : t('toast.disabled', { name: integration.name }),
                    ),
                },
              )
            }
            onCheck={(integration, kind) => setCheck({ integration, kind })}
            onDelete={setDeleting}
          />
        )}
      </section>

      <section aria-labelledby="catalog-title">
        <SectionHeader
          title={<span id="catalog-title">{t('catalog.title')}</span>}
          description={t('catalog.description')}
        />
        {typesQuery.error ? (
          <div className="panel">
            <ErrorState
              error={typesQuery.error}
              onRetry={() => void typesQuery.refetch()}
              size="compact"
            />
          </div>
        ) : (
          <IntegrationCatalog
            types={types}
            counts={counts}
            loading={typesQuery.isPending}
            onSelect={canWrite ? startCreate : undefined}
          />
        )}
      </section>

      <TypePickerDialog
        open={pickerOpen && canWrite}
        onOpenChange={setPickerOpen}
        types={types}
        counts={counts}
        loading={typesQuery.isPending}
        error={typesQuery.error}
        onRetry={() => void typesQuery.refetch()}
        onSelect={startCreate}
      />

      <Sheet open={sheetOpen && Boolean(sheetType)} onOpenChange={setSheetOpen}>
        {sheet && sheetType && (sheet.integrationId === null || sheetIntegration) ? (
          <IntegrationSheetBody
            key={`${sheet.type}:${sheet.integrationId ?? 'new'}`}
            type={sheetType}
            integration={sheetIntegration}
            canWrite={canWrite}
            onCreated={(created) => {
              if (sheetType.supports_webhook)
                setSheet({ type: created.type, integrationId: created.id })
              else setSheetOpen(false)
            }}
            onDone={() => setSheetOpen(false)}
          />
        ) : null}
      </Sheet>

      <IntegrationCheckDialog target={check} onClose={() => setCheck(null)} />

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={t('delete.title', { name: deleting?.name ?? '' })}
        description={t('delete.description')}
        confirmLabel={t('delete.confirm')}
        confirmationText={deleting?.name}
        onConfirm={async () => {
          if (!deleting) return
          await remove.mutateAsync(deleting.id)
          notify.success(t('toast.deleted', { name: deleting.name }))
        }}
      />
    </>
  )
}
