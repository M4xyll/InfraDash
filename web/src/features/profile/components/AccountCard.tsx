import { Languages, UserRound } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Locale, Me } from '@/api/types'
import { Badge } from '@/components/ui/Badge'
import { Avatar } from '@/components/ui/Avatar'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { Field } from '@/components/ui/Field'
import { Select } from '@/components/ui/Select'
import { notify } from '@/components/ui/toast'
import { toSupportedLanguage } from '@/i18n/resources'
import { formatDate } from '@/lib/format'

import { useUpdateProfile } from '../api'
import { DisplayNameForm } from './DisplayNameForm'

const LANGUAGES: { value: Locale; label: string }[] = [
  { value: 'en', label: 'English' },
  { value: 'fr', label: 'Français' },
]

/** Identity (avatar, names, role), display name and interface language. */
export function AccountCard({ me }: { me: Me }) {
  const { t, i18n } = useTranslation('profile')
  const update = useUpdateProfile()
  const { user } = me
  const name = user.display_name || user.username
  const language = toSupportedLanguage(i18n.language)

  const changeLanguage = (lng: Locale) => {
    // Apply at once; the saved preference follows the user to other devices.
    void i18n.changeLanguage(lng)
    if (me.auth_method !== 'session' || user.locale === lng) return
    update.mutate(
      { locale: lng },
      { onError: (error) => notify.error(error, t('account.languageError')) },
    )
  }

  return (
    <Card>
      <CardHeader icon={<UserRound />} title={t('account.title')} />
      <CardBody className="flex flex-col gap-5">
        <div className="flex min-w-0 items-center gap-3.5">
          <Avatar name={name} size="lg" className="size-12 text-base" />
          <div className="min-w-0">
            <p className="truncate text-lg font-display text-fg">{name}</p>
            <p className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-sm text-fg-subtle">
              <span className="font-mono text-xs">{user.username}</span>
              <span aria-hidden>·</span>
              <span className="truncate">{user.email}</span>
            </p>
            <p className="mt-1 flex flex-wrap items-center gap-2 text-xs text-fg-subtle">
              <Badge tone={me.permissions.includes('*') ? 'accent' : 'neutral'}>
                {user.role.name}
              </Badge>
              {t('account.memberSince', { date: formatDate(user.created_at) })}
            </p>
          </div>
        </div>
        <DisplayNameForm me={me} />
        <Field label={t('account.language')} description={t('account.languageHint')}>
          <Select<Locale>
            value={language}
            onValueChange={changeLanguage}
            options={LANGUAGES.map((l) => ({
              value: l.value,
              label: <span lang={l.value}>{l.label}</span>,
              textValue: l.label,
              icon: <Languages />,
            }))}
            className="sm:max-w-60"
          />
        </Field>
      </CardBody>
    </Card>
  )
}
