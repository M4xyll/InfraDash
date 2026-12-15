import { Logo } from '@/components/brand/Logo'
import { LanguageSwitcher } from '@/components/layout/LanguageSwitcher'
import { ThemeToggle } from '@/components/layout/ThemeToggle'
import { useDocumentTitle } from '@/lib/hooks/useDocumentTitle'

import { Actions } from './sections/Actions'
import { Charts } from './sections/Charts'
import { DataDisplay } from './sections/DataDisplay'
import { Feedback } from './sections/Feedback'
import { Forms } from './sections/Forms'
import { Foundations } from './sections/Foundations'

const NAV = [
  { id: 'foundations', label: 'Foundations' },
  { id: 'actions', label: 'Actions and status' },
  { id: 'data', label: 'Data display' },
  { id: 'charts', label: 'Charts' },
  { id: 'forms', label: 'Forms' },
  { id: 'feedback', label: 'Feedback and overlays' },
]

/**
 * /dev/ui: living style guide (development builds only). Every component
 * rendered with realistic demo data, in the current theme and language.
 */
export function StyleGuidePage() {
  useDocumentTitle('Style guide')
  return (
    <div className="min-h-dvh bg-bg">
      <header className="sticky top-0 z-header flex h-14 items-center gap-4 border-b border-line-subtle bg-bg/80 px-6 backdrop-blur-md">
        <Logo size={22} />
        <span className="rounded-xs border border-line px-1.5 py-0.5 text-2xs text-fg-subtle">
          Style guide
        </span>
        <span className="flex-1" />
        <ThemeToggle />
        <LanguageSwitcher variant="text" />
      </header>
      <div className="mx-auto flex max-w-[1400px] gap-10 px-6 py-10">
        <nav aria-label="Sections" className="sticky top-24 hidden h-fit w-48 shrink-0 lg:block">
          <ul className="flex flex-col gap-0.5 text-sm">
            {NAV.map((n) => (
              <li key={n.id}>
                <a
                  href={`#${n.id}`}
                  className="block rounded-md px-2.5 py-1.5 text-fg-subtle transition-colors hover:bg-surface-2 hover:text-fg"
                >
                  {n.label}
                </a>
              </li>
            ))}
          </ul>
        </nav>
        <main className="flex min-w-0 flex-1 flex-col gap-10">
          <div className="flex flex-col gap-2">
            <h1 className="text-3xl font-display text-fg">InfraDash design system</h1>
            <p className="max-w-2xl text-base text-fg-subtle">
              Calm mission control: layered ink surfaces, one ion-blue accent used sparingly, status
              colours reserved for state. Switch theme and language from the header to review both.
            </p>
          </div>
          <Foundations />
          <Actions />
          <DataDisplay />
          <Charts />
          <Forms />
          <Feedback />
        </main>
      </div>
    </div>
  )
}
