import { Link2, Server, SquareStack } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { WizardDraft } from '../../lib/wizard'

const ICONS = { new_server: Server, new_vm: SquareStack, existing: Link2 } as const

/** One-line reminder of the chosen target, at the top of later steps. */
export function TargetSummary({ draft }: { draft: WizardDraft }) {
  const { t } = useTranslation('agents')
  const Icon = ICONS[draft.mode]
  const text =
    draft.mode === 'new_vm'
      ? draft.parent
        ? t('wizard.summary.new_vm', { host: draft.parent.name })
        : t('wizard.summary.new_vm_standalone')
      : draft.mode === 'existing'
        ? t('wizard.summary.existing', { asset: draft.asset?.name ?? '' })
        : t('wizard.summary.new_server')
  return (
    <p className="flex items-center gap-2 rounded-md border border-line-subtle bg-surface-2/50 px-3 py-2 text-sm text-fg-muted">
      <Icon className="size-4 shrink-0 text-accent-ink" aria-hidden />
      <span className="min-w-0 truncate">{text}</span>
    </p>
  )
}
