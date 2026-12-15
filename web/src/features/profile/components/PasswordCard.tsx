import { useQueryClient } from '@tanstack/react-query'
import { KeyRound } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { queryRoots } from '@/api/queryKeys'
import { Button } from '@/components/ui/Button'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { LazyChangePasswordDialog } from '@/features/auth/components/LazyChangePasswordDialog'

/** Password change (the dialog is the one of the user menu). */
export function PasswordCard({ disabled }: { disabled: boolean }) {
  const { t } = useTranslation('profile')
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  return (
    <Card>
      <CardHeader
        icon={<KeyRound />}
        title={t('password.title')}
        description={t('password.description')}
        actions={
          <Button size="sm" onClick={() => setOpen(true)} disabled={disabled}>
            {t('password.change')}
          </Button>
        }
      />
      <CardBody>
        <p className="text-sm text-fg-subtle">{t('password.policy')}</p>
      </CardBody>
      <LazyChangePasswordDialog
        open={open}
        onOpenChange={(next) => {
          setOpen(next)
          // A password change signs out the other sessions.
          if (!next) void queryClient.invalidateQueries({ queryKey: queryRoots.sessions })
        }}
      />
    </Card>
  )
}
