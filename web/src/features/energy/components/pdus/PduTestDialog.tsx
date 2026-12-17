import { FlaskConical } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { EnergyPDU } from '@/api/types'
import { NumberInput } from '@/components/forms/NumberInput'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent, DialogFooter } from '@/components/ui/Dialog'
import { Field } from '@/components/ui/Field'

import { useTestPdu } from '../../api'
import { SOURCE_LIMITS } from '../../lib/sourceForm'
import { TestResultView } from '../TestResultView'

/**
 * Reads one outlet once, to check the profile, OID and multiplier before a
 * server depends on them. Keyed by PDU by the caller, so each PDU starts
 * from its first mapped outlet.
 */
export function PduTestDialog({
  pdu,
  open,
  onOpenChange,
}: {
  pdu: EnergyPDU | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation('energy')
  const formId = useId()
  const test = useTestPdu()
  const [outlet, setOutlet] = useState<number | null>(pdu?.outlets[0]?.outlet ?? 1)
  const valid =
    outlet !== null && Number.isInteger(outlet) && outlet >= 1 && outlet <= SOURCE_LIMITS.maxOutlet
  const mapped = pdu?.outlets.find((o) => o.outlet === outlet)

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) test.reset()
        onOpenChange(next)
      }}
    >
      <DialogContent
        size="md"
        icon={<FlaskConical />}
        title={t('pduTest.title', { name: pdu?.name ?? '' })}
        description={t('pduTest.description')}
      >
        <form
          id={formId}
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            if (pdu && valid) test.mutate({ id: pdu.id, outlet })
          }}
        >
          <Field
            label={t('pduTest.outlet')}
            description={
              mapped ? t('pduTest.mappedTo', { name: mapped.asset.name }) : t('pduTest.outletHint')
            }
            error={outlet !== null && !valid ? t('pduTest.outletInvalid') : undefined}
          >
            <NumberInput
              value={outlet}
              onChange={(v) => {
                setOutlet(v)
                test.reset()
              }}
              min={1}
              max={SOURCE_LIMITS.maxOutlet}
              className="w-32"
            />
          </Field>
          <TestResultView result={test.data} error={test.error} />
        </form>
        <DialogFooter className="-mx-5 mt-5 -mb-5">
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            {t('common:actions.close')}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            icon={<FlaskConical />}
            loading={test.isPending}
            disabled={!valid}
          >
            {t('pduTest.read')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
