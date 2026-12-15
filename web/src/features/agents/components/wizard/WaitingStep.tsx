import { RadioTower } from 'lucide-react'
import { motion, useReducedMotion } from 'motion/react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { EnrollmentToken } from '@/api/types'
import { formatDuration } from '@/lib/format'

export interface WaitingStepProps {
  /** Latest server view of the token (state, uses). */
  token: EnrollmentToken | undefined
  /** Public address agents must reach (from the command). */
  serverUrl: string | null
}

/** Step 4: live "waiting for the agent" with a calm radar and troubleshooting tips. */
export function WaitingStep({ token, serverUrl }: WaitingStepProps) {
  const { t } = useTranslation('agents')
  const elapsed = useElapsedSeconds()
  const dead = token && token.state !== 'active' && token.use_count === 0
  return (
    <div className="flex flex-col items-center gap-6 py-4 text-center">
      <Radar />
      <div className="flex flex-col gap-1.5" aria-live="polite">
        <h3 className="text-lg font-display text-fg">
          {dead ? t(`wizard.waiting.dead.${token.state}`) : t('wizard.waiting.title')}
        </h3>
        <p className="text-sm text-fg-subtle">
          {dead ? t('wizard.waiting.deadHint') : t('wizard.waiting.description')}
        </p>
        <p className="numeric text-xs text-fg-faint">
          {t('wizard.waiting.elapsed', { duration: formatDuration(elapsed) })}
        </p>
      </div>
      <div className="w-full max-w-md rounded-lg border border-line-subtle bg-surface-2/40 p-4 text-left">
        <p className="mb-2 text-xs font-semibold text-fg">{t('wizard.waiting.tipsTitle')}</p>
        <ul className="flex list-disc flex-col gap-1.5 pl-4 text-xs text-fg-subtle marker:text-fg-faint">
          <li>{t('wizard.waiting.tipOutput')}</li>
          <li>{t('wizard.waiting.tipReach', { url: serverUrl ?? window.location.origin })}</li>
          <li>{t('wizard.waiting.tipStatus')}</li>
        </ul>
      </div>
    </div>
  )
}

function useElapsedSeconds(): number {
  const [start] = useState(() => Date.now())
  const [now, setNow] = useState(start)
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [])
  return Math.floor((now - start) / 1000)
}

/** Concentric rings expanding from the antenna; static rings under reduced motion. */
function Radar() {
  const reduce = useReducedMotion()
  return (
    <div aria-hidden className="relative grid size-28 place-items-center">
      {[0, 1, 2].map((i) =>
        reduce ? (
          <span
            key={i}
            className="absolute rounded-full border border-accent/30"
            style={{ inset: `${(2 - i) * 12}%` }}
          />
        ) : (
          <motion.span
            key={i}
            className="absolute inset-0 rounded-full border border-accent/50"
            initial={{ scale: 0.45, opacity: 0 }}
            animate={{ scale: [0.45, 1], opacity: [0.8, 0] }}
            transition={{
              duration: 2.4,
              delay: i * 0.8,
              repeat: Infinity,
              ease: [0.22, 1, 0.36, 1],
            }}
          />
        ),
      )}
      <span className="relative grid size-14 place-items-center rounded-full border border-accent-line bg-accent-soft text-accent-ink shadow-highlight">
        <RadioTower className="size-6" />
      </span>
    </div>
  )
}
