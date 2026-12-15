import { motion } from 'motion/react'
import { Tabs as TabsPrimitive } from 'radix-ui'
import { createContext, useContext, useId, type ComponentPropsWithRef, type ReactNode } from 'react'

import { cn } from '@/lib/cn'

const TabsContext = createContext<{ value: string | undefined; layoutId: string }>({
  value: undefined,
  layoutId: 'tabs',
})

export interface TabsProps extends Omit<ComponentPropsWithRef<typeof TabsPrimitive.Root>, 'value'> {
  value: string
}

/**
 * Controlled tabs with an animated underline. Keep `value` in the URL
 * (useSearchParams) when the tab is a meaningful view.
 */
export function Tabs({ value, className, ...props }: TabsProps) {
  const layoutId = useId()
  return (
    <TabsContext.Provider value={{ value, layoutId }}>
      <TabsPrimitive.Root value={value} className={cn('flex flex-col', className)} {...props} />
    </TabsContext.Provider>
  )
}

export function TabsList({
  className,
  ...props
}: ComponentPropsWithRef<typeof TabsPrimitive.List>) {
  return (
    <TabsPrimitive.List
      className={cn(
        'scrollbar-none flex items-center gap-1 overflow-x-auto border-b border-line',
        className,
      )}
      {...props}
    />
  )
}

export interface TabsTriggerProps extends ComponentPropsWithRef<typeof TabsPrimitive.Trigger> {
  icon?: ReactNode
  /** Small count shown after the label. */
  count?: ReactNode
}

export function TabsTrigger({
  value,
  icon,
  count,
  className,
  children,
  ...props
}: TabsTriggerProps) {
  const ctx = useContext(TabsContext)
  const active = ctx.value === value
  return (
    <TabsPrimitive.Trigger
      value={value}
      className={cn(
        // One line per label: the list scrolls sideways instead of wrapping in narrow containers.
        'relative -mb-px inline-flex h-9 shrink-0 items-center gap-1.5 rounded-t-sm px-2.5 text-sm font-medium whitespace-nowrap text-fg-subtle',
        'transition-colors duration-150 hover:text-fg data-[state=active]:text-fg',
        'focus-visible:outline-offset-[-2px] [&_svg]:size-4',
        className,
      )}
      {...props}
    >
      {icon}
      {children}
      {count !== undefined && count !== null ? (
        <span className="rounded-xs bg-surface-2 px-1 numeric text-2xs text-fg-subtle">
          {count}
        </span>
      ) : null}
      {active ? (
        <motion.span
          layoutId={ctx.layoutId}
          className="absolute inset-x-1.5 -bottom-px h-0.5 rounded-full bg-accent"
          transition={{ type: 'spring', stiffness: 520, damping: 40 }}
        />
      ) : null}
    </TabsPrimitive.Trigger>
  )
}

export function TabsContent({
  className,
  ...props
}: ComponentPropsWithRef<typeof TabsPrimitive.Content>) {
  return (
    <TabsPrimitive.Content
      className={cn(
        'pt-4 focus-visible:outline-none data-[state=active]:animate-fade-in',
        className,
      )}
      {...props}
    />
  )
}
