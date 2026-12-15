import { ShieldCheck, ShieldOff } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Me } from '@/api/types'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { cn } from '@/lib/cn'

import { DisableTwoFactorDialog } from './DisableTwoFactorDialog'
import { TwoFactorSetupDialog } from './TwoFactorSetupDialog'
import type { TwoFactorSetupFlow } from './useTwoFactorSetupFlow'

export interface TwoFactorCardProps {
  me: Me
  flow: TwoFactorSetupFlow
  className?: string
}

/** Two-factor state with enrol / disable actions. */
export function TwoFactorCard({ me, flow, className }: TwoFactorCardProps) {
  const { t } = useTranslation('profile')
  const [disabling, setDisabling] = useState(false)
  const enabled = me.user.totp_enabled
  // 2FA endpoints need a browser session (not an API token).
  const session = me.auth_method === 'session'
  return (
    <Card
      id="two-factor"
      className={cn('scroll-mt-24', me.must_setup_2fa && 'ring-1 ring-degraded/50', className)}
    >
      <CardHeader
        icon={enabled ? <ShieldCheck /> : <ShieldOff />}
        title={t('twoFactor.title')}
        description={t('twoFactor.description')}
        actions={
          enabled ? (
            <Badge tone="up" icon={<ShieldCheck />}>
              {t('twoFactor.on')}
            </Badge>
          ) : (
            <Badge tone={me.must_setup_2fa ? 'degraded' : 'neutral'} dot>
              {me.must_setup_2fa ? t('twoFactor.required') : t('twoFactor.off')}
            </Badge>
          )
        }
      />
      <CardBody className="flex flex-col items-start gap-3">
        <p className="text-sm text-fg-muted">
          {enabled ? t('twoFactor.enabledText') : t('twoFactor.disabledText')}
        </p>
        {enabled ? <p className="text-xs text-fg-subtle">{t('twoFactor.recoveryNote')}</p> : null}
        <div className="mt-1">
          {enabled ? (
            <Button
              size="sm"
              icon={<ShieldOff />}
              onClick={() => setDisabling(true)}
              disabled={!session}
            >
              {t('twoFactor.disable')}
            </Button>
          ) : (
            <Button
              size="sm"
              variant="primary"
              icon={<ShieldCheck />}
              onClick={flow.start}
              disabled={!session}
            >
              {t('twoFactor.setUp')}
            </Button>
          )}
        </div>
      </CardBody>
      <TwoFactorSetupDialog flow={flow} />
      <DisableTwoFactorDialog open={disabling} onOpenChange={setDisabling} />
    </Card>
  )
}
