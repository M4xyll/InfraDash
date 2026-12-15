import { Plug, ShieldHalf } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Can } from '@/components/auth/Can'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { PERMISSIONS } from '@/lib/permissions'

/**
 * First-run state: no mitigation provider yet. Explains where attack data
 * comes from and sends the user to the integrations page.
 */
export function ConnectProviderEmpty() {
  const { t } = useTranslation('ddos')
  return (
    <div className="panel">
      <EmptyState
        icon={<ShieldHalf />}
        title={t('empty.title')}
        description={t('empty.description')}
        action={
          <Can
            perm={PERMISSIONS.integrationsWrite}
            fallback={<p className="text-xs text-fg-subtle">{t('empty.askAdmin')}</p>}
          >
            <Button asChild variant="primary">
              <Link to="/integrations">
                <Plug aria-hidden />
                {t('empty.connect')}
              </Link>
            </Button>
          </Can>
        }
      />
      <ul className="mx-auto grid max-w-3xl gap-3 px-6 pb-10 text-sm sm:grid-cols-3">
        {(['ovh', 'http', 'webhook'] as const).map((key) => (
          <li
            key={key}
            className="flex flex-col gap-1 rounded-lg border border-line-subtle bg-surface-2/50 p-3"
          >
            <span className="font-medium text-fg">{t(`empty.options.${key}.title`)}</span>
            <span className="text-xs text-fg-subtle">{t(`empty.options.${key}.description`)}</span>
          </li>
        ))}
      </ul>
    </div>
  )
}
