import { Plus } from 'lucide-react'
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { EnergyPDU } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useEnergyPdus } from '../api'
import { EnergyPageHeader } from '../components/EnergyPageHeader'
import { DeletePduDialog } from '../components/pdus/DeletePduDialog'
import type { PduAction } from '../components/pdus/PduActionsMenu'
import { PduFormSheet } from '../components/pdus/PduFormSheet'
import { PdusTable } from '../components/pdus/PdusTable'
import { PduTestDialog } from '../components/pdus/PduTestDialog'

interface DialogState {
  kind: 'form' | 'test' | 'delete' | null
  pdu: EnergyPDU | null
}

/** /energy/pdus: power distribution units read over SNMP, and the servers they feed. */
export function EnergyPdusPage() {
  const { t } = useTranslation('energy')
  const canWrite = usePermission(PERMISSIONS.energyWrite)
  const pdus = useEnergyPdus()
  // The PDU stays set after closing so dialogs keep their content while animating out.
  const [dialog, setDialog] = useState<DialogState>({ kind: null, pdu: null })
  const close = (open: boolean) => {
    if (!open) setDialog((d) => ({ ...d, kind: null }))
  }
  const openCreate = useCallback(() => setDialog({ kind: 'form', pdu: null }), [])
  const onAction = useCallback(
    (action: PduAction, pdu: EnergyPDU) =>
      setDialog({ kind: action === 'edit' ? 'form' : action, pdu }),
    [],
  )

  return (
    <>
      <EnergyPageHeader
        page={t('pdus.title')}
        description={t('pdus.description')}
        actions={
          canWrite ? (
            <Button variant="primary" icon={<Plus />} onClick={openCreate}>
              {t('pdus.add')}
            </Button>
          ) : null
        }
      />
      <PdusTable
        pdus={pdus.data}
        loading={pdus.isPending}
        error={pdus.isError && !pdus.data ? pdus.error : null}
        onRetry={() => void pdus.refetch()}
        canWrite={canWrite}
        onAction={onAction}
        onCreate={openCreate}
      />
      <PduFormSheet open={dialog.kind === 'form'} onOpenChange={close} pdu={dialog.pdu} />
      <PduTestDialog
        key={dialog.pdu?.id ?? 'none'}
        open={dialog.kind === 'test'}
        onOpenChange={close}
        pdu={dialog.pdu}
      />
      <DeletePduDialog open={dialog.kind === 'delete'} onOpenChange={close} pdu={dialog.pdu} />
    </>
  )
}
