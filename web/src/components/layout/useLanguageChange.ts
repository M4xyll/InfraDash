import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'

import type { Locale } from '@/api/types'
import { useMe, useUpdateMe } from '@/features/auth/api'

/**
 * Changes the interface language. For a signed-in session user the choice is
 * also saved to the profile: LocaleSync applies the saved locale on every
 * load, so a change that is not saved would be undone by the next reload.
 */
export function useLanguageChange(): (lng: Locale) => void {
  const { i18n } = useTranslation()
  const { data: me } = useMe()
  const { mutate: updateMe } = useUpdateMe()
  const sessionLocale = me?.auth_method === 'session' ? me.user.locale : null
  return useCallback(
    (lng: Locale) => {
      void i18n.changeLanguage(lng)
      if (sessionLocale !== null && sessionLocale !== lng) {
        updateMe({ locale: lng }, { onError: () => undefined })
      }
    },
    [i18n, sessionLocale, updateMe],
  )
}
