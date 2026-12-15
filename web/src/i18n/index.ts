import i18n from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { initReactI18next } from 'react-i18next'

import { setFormatLocale } from '@/lib/format'

import {
  buildResources,
  FALLBACK_LANGUAGE,
  SUPPORTED_LANGUAGES,
  toSupportedLanguage,
} from './resources'

/** localStorage key of the language preference (detector cache). */
export const LANGUAGE_STORAGE_KEY = 'infradash.lang'

const { resources, namespaces } = buildResources(
  import.meta.glob<Record<string, unknown>>('./locales/*/*.json', {
    eager: true,
    import: 'default',
  }),
)

function applyLanguage(lng: string): void {
  const language = toSupportedLanguage(lng)
  setFormatLocale(language)
  document.documentElement.lang = language
}

i18n.on('languageChanged', applyLanguage)

/*
 * Detection order: user.locale (applied after sign-in by app/LocaleSync) >
 * localStorage > browser languages > English.
 */
void i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources,
    ns: namespaces,
    defaultNS: 'common',
    fallbackNS: 'common',
    fallbackLng: FALLBACK_LANGUAGE,
    supportedLngs: [...SUPPORTED_LANGUAGES],
    nonExplicitSupportedLngs: true,
    load: 'languageOnly',
    interpolation: { escapeValue: false },
    returnNull: false,
    detection: {
      order: ['localStorage', 'navigator'],
      lookupLocalStorage: LANGUAGE_STORAGE_KEY,
      caches: ['localStorage'],
    },
    react: { useSuspense: false },
  })

applyLanguage(i18n.resolvedLanguage ?? i18n.language ?? FALLBACK_LANGUAGE)

export default i18n
