import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

export interface SettingsSectionProps {
  id: string
  icon: ReactNode
  title: ReactNode
  description: ReactNode
  children: ReactNode
  className?: string
}

/** One settings group: explanation on the left (top on mobile), fields in a panel. */
export function SettingsSection({
  id,
  icon,
  title,
  description,
  children,
  className,
}: SettingsSectionProps) {
  return (
    <section
      id={id}
      aria-labelledby={`${id}-title`}
      className={cn(
        'grid scroll-mt-20 gap-4 border-b border-line-subtle py-8 first:pt-2 last:border-0',
        'lg:grid-cols-[minmax(0,17rem)_minmax(0,1fr)] lg:gap-10 xl:grid-cols-[minmax(0,20rem)_minmax(0,1fr)]',
        className,
      )}
    >
      <div className="flex flex-col gap-1.5">
        <h2 id={`${id}-title`} className="flex items-center gap-2 text-md font-semibold text-fg">
          <span className="flex text-fg-subtle [&_svg]:size-4" aria-hidden>
            {icon}
          </span>
          {title}
        </h2>
        <p className="text-sm text-fg-subtle">{description}</p>
      </div>
      <div className="flex min-w-0 flex-col gap-5 panel p-4 sm:p-5">{children}</div>
    </section>
  )
}
