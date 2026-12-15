import { Plus } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import { useRegisterCommands } from '@/components/layout/commandRegistry'
import { Button } from '@/components/ui/Button'
import { PageHeader } from '@/components/ui/PageHeader'
import { useMe } from '@/features/auth/api'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { AdminTabs } from '../components/shared/AdminTabs'
import type { TokenOwner } from '../components/tokens/TokenOwnerSelect'
import { TokensPanel } from '../components/tokens/TokensPanel'
import { useCreateParam } from '../hooks/useCreateParam'

/** /admin/tokens: API and kiosk tokens (everyone's with users:read, otherwise your own). */
export function TokensPage() {
  const { t } = useTranslation('admin')
  const { data: me } = useMe()
  const canReadUsers = usePermission(PERMISSIONS.usersRead)
  const [searchParams, setSearchParams] = useSearchParams()
  const [createOpen, setCreateOpen] = useCreateParam()
  // Tokens can only be created from a browser session (not with another token).
  const canCreate = me?.auth_method === 'session'
  const owner: TokenOwner = searchParams.get('owner') ?? (canReadUsers ? 'all' : 'me')

  useRegisterCommands(
    useMemo(
      () =>
        canCreate
          ? [
              {
                id: 'admin.tokens.add',
                label: t('tokens.add'),
                icon: Plus,
                onSelect: () => setCreateOpen(true),
              },
            ]
          : [],
      [canCreate, setCreateOpen, t],
    ),
  )

  return (
    <>
      <PageHeader
        title={t('tokens.title')}
        description={canReadUsers ? t('tokens.description') : t('tokens.descriptionOwn')}
        actions={
          canCreate ? (
            <Button variant="primary" icon={<Plus />} onClick={() => setCreateOpen(true)}>
              {t('tokens.add')}
            </Button>
          ) : null
        }
      />
      <AdminTabs />
      <TokensPanel
        scope="manage"
        owner={owner}
        onOwnerChange={(next) =>
          setSearchParams(
            (prev) => {
              const params = new URLSearchParams(prev)
              params.set('owner', next)
              return params
            },
            { replace: true },
          )
        }
        createOpen={createOpen && canCreate}
        onCreateOpenChange={setCreateOpen}
        canCreate={canCreate}
      />
    </>
  )
}
