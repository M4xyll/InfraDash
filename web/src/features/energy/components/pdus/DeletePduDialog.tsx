import { CircleAlert } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { hasStatus } from '@/api/errors'
import type { EnergyPDU } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeletePdu } from '../../api'

/**
 * Confirms deleting a PDU. The server refuses (409) while an outlet still
 * feeds a server; the dialog says so up front and shows the server's
 * message if the mapping changed meanwhile.
 */
export function DeletePduDialog({
  pdu,
  open,
  onOpenChange,
}: {
  pdu: EnergyPDU | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation('energy')
  const remove = useDeletePdu()
  const [conflict, setConflict] = useState<string | null>(null)
  const mapped = pdu?.outlets ?? []

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) setConflict(null)
        onOpenChange(next)
      }}
      title={t('pduDelete.title', { name: pdu?.name ?? '' })}
      description={
        mapped.length > 0
          ? t('pduDelete.mapped', { count: mapped.length })
          : t('pduDelete.description')
      }
      confirmLabel={t('pduDelete.confirm')}
      onConfirm={async () => {
        if (!pdu) return
        try {
          await remove.mutateAsync(pdu.id)
          notify.success(t('pduDelete.done', { name: pdu.name }))
        } catch (error) {
          if (hasStatus(error, 409)) {
            setConflict(error instanceof Error ? error.message : t('pduDelete.conflict'))
          } else {
            notify.error(error)
          }
          // Keeps the dialog open.
          throw error
        }
      }}
    >
      {mapped.length > 0 ? (
        <ul className="flex flex-col gap-0.5 rounded-md border border-line-subtle bg-surface-2/50 px-3 py-2 text-sm">
          {mapped.map((o) => (
            <li key={o.outlet} className="flex gap-2">
              <span className="w-10 numeric text-fg-subtle">#{o.outlet}</span>
              <span className="text-fg">{o.asset.name}</span>
            </li>
          ))}
        </ul>
      ) : null}
      {conflict ? (
        <p
          role="alert"
          className="flex items-start gap-2 rounded-md border border-down/30 bg-down-soft px-3 py-2 text-sm text-fg"
        >
          <CircleAlert className="mt-0.5 size-4 shrink-0 text-down" aria-hidden />
          {conflict}
        </p>
      ) : null}
    </ConfirmDialog>
  )
}
