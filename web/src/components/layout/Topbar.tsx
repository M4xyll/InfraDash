import { Menu } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { IconButton } from '@/components/ui/IconButton'
import { UpdateBadge } from '@/features/updates/components/UpdateBadge'

import { ConnectionIndicator } from './ConnectionIndicator'
import { LanguageSwitcher } from './LanguageSwitcher'
import { RouteBreadcrumbs } from './RouteBreadcrumbs'
import { SearchTrigger } from './SearchTrigger'
import { ThemeToggle } from './ThemeToggle'
import { UserMenu } from './UserMenu'

/** Sticky top bar: breadcrumbs, search, live indicator, preferences, account. */
export function Topbar({ onOpenNav }: { onOpenNav: () => void }) {
  const { t } = useTranslation()
  return (
    <header className="sticky top-0 z-header flex h-(--topbar-height) shrink-0 items-center gap-3 border-b border-line-subtle bg-bg/80 px-3 backdrop-blur-md sm:px-4 lg:px-6">
      <IconButton
        label={t('layout:nav.open')}
        icon={<Menu />}
        variant="ghost"
        tooltip={false}
        onClick={onOpenNav}
        className="lg:hidden"
      />
      <RouteBreadcrumbs className="flex-1" />
      {/* ml-auto keeps the controls right-aligned on pages without breadcrumbs (404). */}
      <div className="ml-auto flex items-center gap-1.5">
        <SearchTrigger />
        <UpdateBadge />
        <ConnectionIndicator className="hidden sm:inline-flex" />
        <ThemeToggle />
        <LanguageSwitcher />
        <span aria-hidden className="mx-1 h-5 w-px bg-line" />
        <UserMenu />
      </div>
    </header>
  )
}
