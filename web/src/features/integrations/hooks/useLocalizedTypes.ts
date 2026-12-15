import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { useIntegrationTypes } from '../api'
import { localizeType } from '../lib/fieldText'

/** The integration catalogue with labels translated when the locale knows them. */
export function useLocalizedTypes() {
  const { t, i18n } = useTranslation('integrations')
  const query = useIntegrationTypes()
  const types = useMemo(
    () =>
      query.data?.map((type) =>
        localizeType(type, (key) => (i18n.exists(key) ? t(key) : undefined)),
      ),
    [query.data, t, i18n],
  )
  return { query, types }
}
