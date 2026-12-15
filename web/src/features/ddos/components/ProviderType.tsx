import { useTranslation } from 'react-i18next'

/** Human name of a provider type ("ddos_ovh" → "OVHcloud"); unknown types show as-is. */
export function ProviderType({ type }: { type: string }) {
  const { t } = useTranslation('ddos')
  return <>{t(`providers.types.${type}`, { defaultValue: type })}</>
}
