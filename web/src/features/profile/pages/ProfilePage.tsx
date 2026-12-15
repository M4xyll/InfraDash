import { useTranslation } from 'react-i18next'

import { PageHeader } from '@/components/ui/PageHeader'
import { Skeleton } from '@/components/ui/Skeleton'
import { useMe } from '@/features/auth/api'

import { AccountCard } from '../components/AccountCard'
import { PasswordCard } from '../components/PasswordCard'
import { PersonalTokensSection } from '../components/PersonalTokensSection'
import { SessionsCard } from '../components/sessions/SessionsCard'
import { MustSetupTwoFactor } from '../components/twoFactor/MustSetupTwoFactor'
import { TwoFactorCard } from '../components/twoFactor/TwoFactorCard'
import { useTwoFactorSetupFlow } from '../components/twoFactor/useTwoFactorSetupFlow'

/** /profile: own account, password, two-factor, sessions and personal tokens. */
export function ProfilePage() {
  const { t } = useTranslation('profile')
  const { data: me } = useMe()
  const flow = useTwoFactorSetupFlow()
  const session = me?.auth_method === 'session'

  return (
    <div className="mx-auto w-full max-w-6xl">
      <PageHeader title={t('profile.title')} description={t('profile.description')} />
      {me ? (
        <div className="flex flex-col gap-5 lg:gap-6">
          {me.must_setup_2fa ? (
            <MustSetupTwoFactor onStart={flow.start} disabled={!session} />
          ) : null}
          <div className="grid items-start gap-5 lg:grid-cols-2 lg:gap-6">
            <AccountCard me={me} />
            <div className="flex flex-col gap-5 lg:gap-6">
              <TwoFactorCard me={me} flow={flow} />
              <PasswordCard disabled={!session} />
            </div>
          </div>
          <SessionsCard />
          <PersonalTokensSection me={me} />
        </div>
      ) : (
        <div aria-busy className="grid gap-5 lg:grid-cols-2 lg:gap-6">
          <Skeleton className="h-80 rounded-lg" />
          <div className="flex flex-col gap-5 lg:gap-6">
            <Skeleton className="h-44 rounded-lg" />
            <Skeleton className="h-32 rounded-lg" />
          </div>
        </div>
      )}
    </div>
  )
}
