import { motion, useReducedMotion } from 'motion/react'
import { useTranslation } from 'react-i18next'

import type { EnrollmentToken } from '@/api/types'

import { remainingUses } from '../../lib/agentState'
import type { EnrolledAgent } from '../../lib/wizard'

export interface ConnectedStepProps {
  enrolled: EnrolledAgent
  token: EnrollmentToken | undefined
}

const EASE = [0.22, 1, 0.36, 1] as const

/** Success: the check mark draws itself, then the new agent is named. */
export function ConnectedStep({ enrolled, token }: ConnectedStepProps) {
  const { t } = useTranslation('agents')
  const reduce = useReducedMotion()
  const name = enrolled.hostname ?? enrolled.assetName
  const left = token ? remainingUses(token) : 0
  return (
    <div className="flex flex-col items-center gap-5 py-6 text-center" role="status">
      <div className="relative grid size-20 place-items-center">
        {!reduce ? (
          <motion.span
            aria-hidden
            className="absolute inset-0 rounded-full bg-up-soft"
            initial={{ scale: 0.6, opacity: 0 }}
            animate={{ scale: [0.6, 1.25, 1], opacity: [0, 0.9, 0.6] }}
            transition={{ duration: 0.7, ease: EASE }}
          />
        ) : (
          <span aria-hidden className="absolute inset-0 rounded-full bg-up-soft opacity-60" />
        )}
        <svg viewBox="0 0 64 64" className="relative size-16" aria-hidden>
          <motion.circle
            cx="32"
            cy="32"
            r="29"
            fill="none"
            className="stroke-up"
            strokeWidth="2"
            initial={reduce ? false : { pathLength: 0, opacity: 0 }}
            animate={{ pathLength: 1, opacity: 1 }}
            transition={{ duration: 0.6, ease: EASE }}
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
            transition={{ duration: 0.35, delay: 0.45, ease: EASE }}
          />
        </svg>
      </div>
      <motion.div
        className="flex flex-col gap-1.5"
        initial={reduce ? false : { opacity: 0, y: 6 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.3, delay: 0.55, ease: EASE }}
      >
        <h3 className="text-xl font-display text-fg">
          {name ? t('wizard.connected.titleNamed', { name }) : t('wizard.connected.title')}
        </h3>
        <p className="text-sm text-fg-subtle">{t('wizard.connected.description')}</p>
        {token && token.max_uses > 1 ? (
          <p className="text-sm text-fg-muted">
            {t('wizard.connected.remaining', { count: left, used: token.use_count })}
          </p>
        ) : null}
      </motion.div>
    </div>
  )
}
