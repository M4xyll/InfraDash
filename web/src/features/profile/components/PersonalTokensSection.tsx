import { Lock, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { Me } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { TokensPanel } from '@/features/admin/components/tokens/TokensPanel'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

/** The caller's own API and kiosk tokens (the admin tokens table, scoped to "me"). */
export function PersonalTokensSection({ me, className }: { me: Me; className?: string }) {
  const { t } = useTranslation('profile')
  const [createOpen, setCreateOpen] = useState(false)
  const canSeeAll = usePermission(PERMISSIONS.usersRead)
  // Tokens are created from a browser session only; the server refuses the
  // token endpoints until a required 2FA is set up.
  const locked = me.must_setup_2fa
  const canCreate = me.auth_method === 'session' && !locked

  return (
    <section aria-labelledby="personal-tokens-title" className={className}>
      <SectionHeader
        title={<span id="personal-tokens-title">{t('tokens.title')}</span>}
        description={t('tokens.description')}
        className="max-sm:flex-col max-sm:items-start"
        actions={
          <>
            {canSeeAll && !locked ? (
              <Button asChild size="sm" variant="ghost">
                <Link to="/admin/tokens">{t('tokens.manageAll')}</Link>
              </Button>
            ) : null}
            {canCreate ? (
              <Button
                size="sm"
                variant="primary"
                icon={<Plus />}
                onClick={() => setCreateOpen(true)}
              >
                {t('tokens.add')}
              </Button>
            ) : null}
          </>
        }
      />
      {locked ? (
        <div className="panel">
          <EmptyState
            size="compact"
            icon={<Lock />}
            title={t('tokens.locked.title')}
            description={t('tokens.locked.description')}
          />
        </div>
      ) : (
        <TokensPanel
          scope="own"
          createOpen={createOpen}
          onCreateOpenChange={setCreateOpen}
          canCreate={canCreate}
        />
      )}
    </section>
  )
}
