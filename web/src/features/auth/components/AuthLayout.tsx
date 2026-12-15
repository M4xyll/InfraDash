import { motion } from 'motion/react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Logo } from '@/components/brand/Logo'
import { LanguageSwitcher } from '@/components/layout/LanguageSwitcher'
import { ThemeToggle } from '@/components/layout/ThemeToggle'
import { cn } from '@/lib/cn'

import { useSetupStatus } from '../api'
import { AuthBackdrop } from './AuthBackdrop'
import { InsecureContextNotice } from './InsecureContextNotice'

export interface AuthLayoutProps {
  children: ReactNode
  /** Wider column (setup wizard). */
  width?: 'default' | 'wide'
}

/** Full-screen frame of the public pages (/login, /login/2fa, /setup). */
export function AuthLayout({ children, width = 'default' }: AuthLayoutProps) {
  const { t } = useTranslation()
  const status = useSetupStatus()
  return (
    <div className="relative isolate flex min-h-dvh flex-col overflow-hidden bg-bg">
      <AuthBackdrop />
      <header className="relative flex h-16 shrink-0 items-center justify-between px-5 sm:px-8">
        <Logo size={24} />
        <div className="flex items-center gap-1">
          <LanguageSwitcher variant="text" />
          <ThemeToggle />
        </div>
      </header>
      <main className="relative flex flex-1 items-center justify-center px-4 py-8 sm:py-12">
        <motion.div
          initial={{ opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.4, ease: [0.22, 1, 0.36, 1] }}
          className={cn('w-full', width === 'wide' ? 'max-w-[34rem]' : 'max-w-[25rem]')}
        >
          <InsecureContextNotice className="mb-4" />
          {children}
        </motion.div>
      </main>
      <footer className="relative flex h-14 shrink-0 items-center justify-between gap-4 px-5 text-xs text-fg-faint sm:px-8">
        <span>{t('auth:footer.tagline')}</span>
        {status.data?.version ? (
          <span className="font-mono numeric">{`v${status.data.version.replace(/^v/, '')}`}</span>
        ) : null}
      </footer>
    </div>
  )
}

export interface AuthCardProps {
  title: ReactNode
  description?: ReactNode
  /** Rendered above the title (e.g. a step indicator). */
  eyebrow?: ReactNode
  children: ReactNode
  footer?: ReactNode
  className?: string
}

/** The panel holding an auth form. */
export function AuthCard({
  title,
  description,
  eyebrow,
  children,
  footer,
  className,
}: AuthCardProps) {
  return (
    <section
      className={cn(
        'overflow-hidden rounded-xl border border-line bg-surface-1/90 shadow-lg backdrop-blur-md',
        className,
      )}
    >
      <div className="flex flex-col gap-6 p-6 sm:p-8">
        <header className="flex flex-col gap-2">
          {eyebrow}
          <h1 className="text-2xl font-display text-fg">{title}</h1>
          {description ? <p className="text-base text-fg-subtle">{description}</p> : null}
        </header>
        {children}
      </div>
      {footer ? (
        <div className="border-t border-line-subtle bg-surface-2/40 px-6 py-4 text-sm text-fg-subtle sm:px-8">
          {footer}
        </div>
      ) : null}
    </section>
  )
}
