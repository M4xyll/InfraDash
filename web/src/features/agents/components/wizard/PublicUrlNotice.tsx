import { TriangleAlert } from 'lucide-react'
import { Trans, useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useInstanceSettings } from '../../api'
import { serverUrlOf } from '../../lib/enrollment'

/**
 * Warns when `instance.public_url` is empty: the server then guessed its
 * address from this browser's request, which agents may not reach (proxy,
 * localhost, internal name).
 */
export function PublicUrlNotice({ command }: { command: string }) {
  const { t } = useTranslation('agents')
  const canRead = usePermission(PERMISSIONS.settingsRead)
  const settings = useInstanceSettings(canRead)
  if (!settings.data || settings.data['instance.public_url'].trim() !== '') return null
  const url = serverUrlOf(command) ?? window.location.origin
  return (
    <div
      role="note"
      className="flex items-start gap-2.5 rounded-lg border border-degraded/30 bg-degraded-soft px-3 py-2.5 text-sm"
    >
      <TriangleAlert className="mt-0.5 size-4 shrink-0 text-degraded" aria-hidden />
      <p className="text-fg-muted">
        <Trans
          t={t}
          i18nKey="wizard.install.publicUrlMissing"
          values={{ url }}
          components={{
            code: <code className="font-mono text-[0.78rem] break-all text-fg" />,
            settings: (
              <Link
                to="/settings"
                className="font-medium text-accent-ink underline underline-offset-2"
              />
            ),
          }}
        />
      </p>
    </div>
  )
}
