import { Container, KeyRound, Layers } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { CreateEnrollmentTokenResponse } from '@/api/types'
import { formatDateTime } from '@/lib/format'

import type { WizardDraft } from '../../lib/wizard'

import { ChecksumsPanel } from './ChecksumsPanel'
import { InstallCommandTabs } from './InstallCommandTabs'
import { PublicUrlNotice } from './PublicUrlNotice'
import { TargetSummary } from './TargetSummary'

export interface InstallStepProps {
  draft: WizardDraft
  enrollment: CreateEnrollmentTokenResponse
}

/** Step 3: the one-time command, with host notes and binary checksums. */
export function InstallStep({ draft, enrollment }: InstallStepProps) {
  const { t } = useTranslation('agents')
  const { token } = enrollment
  return (
    <div className="flex flex-col gap-4">
      <TargetSummary draft={draft} />

      <div
        role="note"
        className="flex items-start gap-2.5 rounded-lg border border-accent-line bg-accent-soft px-3 py-2.5 text-sm"
      >
        <KeyRound className="mt-0.5 size-4 shrink-0 text-accent-ink" aria-hidden />
        <div className="flex flex-col gap-0.5">
          <span className="font-medium text-fg">{t('wizard.install.onceTitle')}</span>
          <span className="text-fg-muted">
            {t('wizard.install.onceBody', {
              count: token.max_uses,
              date: formatDateTime(token.expires_at),
            })}
          </span>
        </div>
      </div>

      <PublicUrlNotice command={enrollment.install.command} />

      <InstallCommandTabs install={enrollment.install} />

      <ul className="grid gap-2 sm:grid-cols-2">
        <HostNote icon={<Container />} title={t('wizard.install.dockerTitle')}>
          {t('wizard.install.dockerBody')}
        </HostNote>
        <HostNote icon={<Layers />} title={t('wizard.install.proxmoxTitle')}>
          {t('wizard.install.proxmoxBody')}
        </HostNote>
      </ul>

      <ChecksumsPanel />
    </div>
  )
}

function HostNote({
  icon,
  title,
  children,
}: {
  icon: ReactNode
  title: string
  children: ReactNode
}) {
  return (
    <li className="flex gap-2.5 rounded-md border border-line-subtle bg-surface-2/40 px-3 py-2.5">
      <span aria-hidden className="mt-0.5 text-fg-subtle [&_svg]:size-4">
        {icon}
      </span>
      <span className="flex flex-col gap-0.5">
        <span className="text-xs font-semibold text-fg">{title}</span>
        <span className="text-xs text-fg-subtle">{children}</span>
      </span>
    </li>
  )
}
