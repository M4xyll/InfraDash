import { Download, LifeBuoy } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/Button'
import { Checkbox } from '@/components/ui/Checkbox'
import { CopyButton } from '@/components/ui/CopyButton'
import { useMe } from '@/features/auth/api'
import { useInstanceName } from '@/lib/hooks/useInstanceName'

import { downloadTextFile, recoveryCodesFilename, recoveryCodesText } from '../../lib/recoveryCodes'

export interface RecoveryCodesViewProps {
  codes: readonly string[]
  saved: boolean
  onSavedChange: (saved: boolean) => void
}

/**
 * One-time display of the recovery codes, with copy and .txt download.
 * The dialog can only be closed once the user confirms they saved them.
 */
export function RecoveryCodesView({ codes, saved, onSavedChange }: RecoveryCodesViewProps) {
  const { t } = useTranslation('profile')
  const { data: me } = useMe()
  const instanceName = useInstanceName()

  const download = () => {
    const text = recoveryCodesText(codes, {
      instanceName,
      username: me?.user.username ?? '',
      origin: window.location.origin,
      generatedAt: new Date(),
    })
    downloadTextFile(recoveryCodesFilename(instanceName), text)
  }

  return (
    <div className="flex flex-col gap-4">
      <p className="flex items-start gap-2 rounded-md border border-degraded/30 bg-degraded-soft px-3 py-2.5 text-sm text-fg">
        <LifeBuoy className="mt-0.5 size-4 shrink-0 text-degraded" aria-hidden />
        <span>{t('twoFactor.codes.warning')}</span>
      </p>
      <ol
        aria-label={t('twoFactor.codes.listLabel')}
        className="grid grid-cols-1 gap-x-6 gap-y-1.5 rounded-lg border border-line bg-surface-inset px-4 py-3 min-[420px]:grid-cols-2"
      >
        {codes.map((code, i) => (
          <li key={code} className="flex items-baseline gap-2.5 font-mono text-sm">
            <span aria-hidden className="w-4 text-right numeric text-2xs text-fg-faint">
              {i + 1}
            </span>
            <span className="tracking-wide text-fg select-all">{code}</span>
          </li>
        ))}
      </ol>
      <div className="flex flex-wrap gap-2">
        <CopyButton value={codes.join('\n')} size="sm" variant="secondary">
          {t('twoFactor.codes.copy')}
        </CopyButton>
        <Button size="sm" icon={<Download />} onClick={download}>
          {t('twoFactor.codes.download')}
        </Button>
      </div>
      <div className="rounded-md border border-line bg-surface-2/40 px-3 py-2.5">
        <Checkbox
          checked={saved}
          onCheckedChange={(checked) => onSavedChange(checked === true)}
          label={t('twoFactor.codes.confirm')}
          description={t('twoFactor.codes.confirmHint')}
        />
      </div>
    </div>
  )
}
