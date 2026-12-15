import { ArrowDownFromLine, ArrowRightFromLine } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { IconButton } from '@/components/ui/IconButton'
import { cn } from '@/lib/cn'

import type { LayoutDirection } from '../../lib/types'

/** Top-down or left-to-right tree (switching re-arranges the graph). */
export function DirectionToggle({
  value,
  onChange,
}: {
  value: LayoutDirection
  onChange: (direction: LayoutDirection) => void
}) {
  const { t } = useTranslation('topology')
  const options: { value: LayoutDirection; label: string; icon: ReactNode }[] = [
    { value: 'DOWN', label: t('direction.down'), icon: <ArrowDownFromLine /> },
    { value: 'RIGHT', label: t('direction.right'), icon: <ArrowRightFromLine /> },
  ]
  return (
    <div
      role="group"
      aria-label={t('direction.label')}
      className="flex items-center rounded-md border border-line bg-surface-2 p-0.5"
    >
      {options.map((option) => (
        <IconButton
          key={option.value}
          size="xs"
          label={option.label}
          icon={option.icon}
          aria-pressed={value === option.value}
          onClick={() => onChange(option.value)}
          className={cn(
            'size-6.5',
            value === option.value && 'bg-surface-3 text-fg shadow-xs hover:bg-surface-3',
          )}
        />
      ))}
    </div>
  )
}
