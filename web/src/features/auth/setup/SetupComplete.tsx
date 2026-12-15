import { ArrowRight, RadioTower, Server, Users } from 'lucide-react'
import { motion, useReducedMotion } from 'motion/react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Button } from '@/components/ui/Button'

const NEXT_STEPS = [
  { key: 'servers', to: '/servers?create=1', icon: Server },
  { key: 'agents', to: '/agents', icon: RadioTower },
  { key: 'users', to: '/admin/users', icon: Users },
] as const

/** Final screen: the instance is ready. */
export function SetupComplete({ instanceName }: { instanceName: string }) {
  const { t } = useTranslation()
  const reduce = useReducedMotion()
  return (
    <div className="flex flex-col items-center gap-6 px-6 py-10 text-center sm:px-10">
      <svg viewBox="0 0 64 64" className="size-16" aria-hidden>
        <motion.circle
          cx="32"
          cy="32"
          r="29"
          fill="none"
          className="stroke-up"
          strokeWidth="2"
          initial={reduce ? false : { pathLength: 0, opacity: 0 }}
          animate={{ pathLength: 1, opacity: 1 }}
          transition={{ duration: 0.6, ease: [0.22, 1, 0.36, 1] }}
        />
        <motion.path
          d="M20 33.5 L28.5 42 L44.5 24"
          fill="none"
          className="stroke-up"
          strokeWidth="3"
          strokeLinecap="round"
          strokeLinejoin="round"
          initial={reduce ? false : { pathLength: 0 }}
          animate={{ pathLength: 1 }}
          transition={{ duration: 0.35, delay: 0.45, ease: [0.22, 1, 0.36, 1] }}
        />
      </svg>
      <div className="flex flex-col gap-2">
        <h1 className="text-2xl font-display text-fg">
          {t('auth:setup.done.title', { name: instanceName })}
        </h1>
        <p className="text-base text-fg-subtle">{t('auth:setup.done.description')}</p>
      </div>
      <ul className="flex w-full flex-col gap-2 text-left">
        {NEXT_STEPS.map(({ key, to, icon: Icon }) => (
          <li key={key}>
            <Link
              to={to}
              className="group flex items-center gap-3 rounded-lg border border-line bg-surface-inset px-3.5 py-3 transition-colors hover:border-line-strong hover:bg-surface-2"
            >
              <Icon
                className="size-4 shrink-0 text-fg-subtle group-hover:text-accent"
                aria-hidden
              />
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="text-sm font-medium text-fg">
                  {t(`auth:setup.done.next.${key}.title`)}
                </span>
                <span className="text-xs text-fg-subtle">
                  {t(`auth:setup.done.next.${key}.description`)}
                </span>
              </span>
            </Link>
          </li>
        ))}
      </ul>
      <Button asChild variant="primary" size="lg" className="w-full">
        <Link to="/">
          {t('auth:setup.done.open')}
          <ArrowRight aria-hidden />
        </Link>
      </Button>
    </div>
  )
}
