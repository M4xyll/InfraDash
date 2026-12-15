import { ClipboardList } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Subnet } from '@/api/types'
import { CodeBlock } from '@/components/ui/CodeBlock'
import { Dialog, DialogContent } from '@/components/ui/Dialog'
import { ErrorState } from '@/components/ui/ErrorState'
import { Field } from '@/components/ui/Field'
import { Select } from '@/components/ui/Select'
import { SkeletonText } from '@/components/ui/Skeleton'

import { useFreeAddresses } from '../api'

const LIMITS = ['8', '16', '32', '64', '128', '256'] as const
type Limit = (typeof LIMITS)[number]

export interface FreeAddressesDialogProps {
  subnet: Subnet
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Lists the first free host addresses (GET /free) as a copyable block. */
export function FreeAddressesDialog({ subnet, open, onOpenChange }: FreeAddressesDialogProps) {
  const { t } = useTranslation('ipam')
  const [limit, setLimit] = useState<Limit>('16')
  const free = useFreeAddresses(subnet.id, Number(limit), { enabled: open })
  const items = free.data?.items ?? []

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        size="md"
        icon={<ClipboardList />}
        title={t('free.title')}
        description={t('free.description', { cidr: subnet.cidr })}
      >
        <div className="flex flex-col gap-4">
          <Field label={t('free.count')} className="w-40">
            <Select<Limit>
              value={limit}
              onValueChange={setLimit}
              options={LIMITS.map((l) => ({ value: l, label: l }))}
              size="sm"
            />
          </Field>
          {free.error ? (
            <ErrorState error={free.error} onRetry={() => void free.refetch()} size="compact" />
          ) : free.isPending ? (
            <SkeletonText lines={4} />
          ) : items.length === 0 ? (
            <p className="rounded-md border border-line bg-surface-inset px-3 py-4 text-center text-sm text-fg-subtle">
              {t('free.none')}
            </p>
          ) : (
            <>
              <CodeBlock
                code={items.join('\n')}
                copyLabel={t('free.copyAll')}
                className="max-h-72 overflow-y-auto"
              />
              <p className="text-xs text-fg-subtle" aria-live="polite">
                {t('free.showing', { count: items.length })}
              </p>
            </>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
