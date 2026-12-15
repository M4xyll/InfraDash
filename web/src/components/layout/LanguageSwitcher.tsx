import { Languages } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Locale } from '@/api/types'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'
import { toSupportedLanguage } from '@/i18n/resources'

import { useLanguageChange } from './useLanguageChange'

const LANGUAGES: { value: Locale; label: string }[] = [
  { value: 'en', label: 'English' },
  { value: 'fr', label: 'Français' },
]

/** EN/FR switcher. Signed-in session users also get it saved to their profile. */
export function LanguageSwitcher({ variant = 'icon' }: { variant?: 'icon' | 'text' }) {
  const { t, i18n } = useTranslation()
  const change = useLanguageChange()
  const current = toSupportedLanguage(i18n.language)

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        {variant === 'icon' ? (
          <IconButton label={t('layout:language.label')} icon={<Languages />} tooltip={false} />
        ) : (
          <button
            type="button"
            className="inline-flex h-7 items-center gap-1.5 rounded-md px-2 text-xs font-medium text-fg-subtle transition-colors hover:bg-surface-2 hover:text-fg"
            aria-label={t('layout:language.label')}
          >
            <Languages className="size-3.5" aria-hidden />
            {current.toUpperCase()}
          </button>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent className="min-w-36">
        <DropdownMenuLabel>{t('layout:language.label')}</DropdownMenuLabel>
        <DropdownMenuRadioGroup value={current} onValueChange={(v) => change(v as Locale)}>
          {LANGUAGES.map((l) => (
            <DropdownMenuRadioItem key={l.value} value={l.value} lang={l.value}>
              {l.label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
