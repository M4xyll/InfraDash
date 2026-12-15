import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { meQueryOptions } from '@/features/auth/api'
import { toSupportedLanguage } from '@/i18n/resources'

/**
 * Applies the signed-in user's saved language once per user (it outranks
 * the browser language). Later changes come from the language switcher,
 * which also saves them to the profile.
 */
export function LocaleSync() {
  const { i18n } = useTranslation()
  const { data: me } = useQuery({ ...meQueryOptions, enabled: false })
  const appliedFor = useRef<string | null>(null)
  const userId = me?.user.id
  const locale = me?.user.locale

  useEffect(() => {
    if (!userId || !locale || appliedFor.current === userId) return
    appliedFor.current = userId
    if (toSupportedLanguage(i18n.language) !== locale) void i18n.changeLanguage(locale)
  }, [userId, locale, i18n])
  return null
}
