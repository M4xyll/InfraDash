import { CircleAlert, CircleCheck, Info, TriangleAlert } from 'lucide-react'
import { Toaster as SonnerToaster } from 'sonner'

import { useTheme } from '@/lib/theme/useTheme'

import { Spinner } from './Spinner'

/** Toast viewport, mounted once in app/providers.tsx. */
export function Toaster() {
  const { resolved } = useTheme()
  return (
    <SonnerToaster
      theme={resolved}
      position="bottom-right"
      gap={8}
      visibleToasts={4}
      closeButton
      icons={{
        success: <CircleCheck className="size-4 text-up" aria-hidden />,
        error: <CircleAlert className="size-4 text-down" aria-hidden />,
        warning: <TriangleAlert className="size-4 text-degraded" aria-hidden />,
        info: <Info className="size-4 text-accent-ink" aria-hidden />,
        loading: <Spinner size={16} label={null} className="text-fg-subtle" />,
      }}
      toastOptions={{
        unstyled: true,
        classNames: {
          toast:
            'group pointer-events-auto flex w-[var(--width)] items-start gap-2.5 rounded-lg border border-line bg-surface-3 py-3 pr-8 pl-3 text-sm text-fg shadow-lg',
          title: 'font-medium leading-snug',
          description: 'mt-0.5 text-xs text-fg-subtle',
          icon: 'mt-0.5 flex shrink-0',
          closeButton:
            'absolute! top-2.5! right-2! left-auto! grid size-5 place-items-center rounded-sm border-0! bg-transparent! text-fg-subtle! transform-none! hover:bg-surface-2! hover:text-fg!',
          actionButton:
            'ml-auto h-6 shrink-0 rounded-sm bg-accent px-2 text-xs font-medium text-accent-fg',
          cancelButton: 'ml-auto h-6 shrink-0 rounded-sm bg-surface-2 px-2 text-xs text-fg-muted',
        },
      }}
      style={{ zIndex: 'var(--z-toast)' }}
    />
  )
}
