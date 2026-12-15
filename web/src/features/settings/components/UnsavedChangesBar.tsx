import { CircleDot, Undo2 } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/Button'

export interface UnsavedChangesBarProps {
  /** Number of changed settings (0 hides the bar). */
  count: number
  formId: string
  saving: boolean
  onDiscard: () => void
}

/**
 * Floating bar pinned to the bottom of the viewport while the form has
 * changes: the save action is always reachable, wherever the user scrolled.
 */
export function UnsavedChangesBar({ count, formId, saving, onDiscard }: UnsavedChangesBarProps) {
  const { t } = useTranslation('settings')
  return (
    <AnimatePresence>
      {count > 0 ? (
        <motion.div
          key="unsaved"
          initial={{ opacity: 0, y: 16 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: 16 }}
          transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
          className="sticky bottom-4 z-sticky mt-6 flex justify-center px-2"
        >
          <div
            role="region"
            aria-label={t('unsaved.label')}
            className="flex w-full max-w-2xl flex-wrap items-center gap-3 rounded-xl border border-line-strong bg-surface-3/95 px-4 py-2.5 shadow-lg backdrop-blur-sm"
          >
            <p
              className="flex min-w-0 flex-1 items-center gap-2 text-sm text-fg"
              aria-live="polite"
            >
              <CircleDot className="size-4 shrink-0 text-accent-ink" aria-hidden />
              {t('unsaved.message', { count })}
            </p>
            <div className="flex items-center gap-2">
              <Button variant="ghost" icon={<Undo2 />} onClick={onDiscard} disabled={saving}>
                {t('unsaved.discard')}
              </Button>
              <Button type="submit" form={formId} variant="primary" loading={saving}>
                {t('unsaved.save')}
              </Button>
            </div>
          </div>
        </motion.div>
      ) : null}
    </AnimatePresence>
  )
}
