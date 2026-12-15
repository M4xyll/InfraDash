import { ChevronRight } from 'lucide-react'
import { Fragment, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { cn } from '@/lib/cn'
import { useDocumentTitle } from '@/lib/hooks/useDocumentTitle'

export interface Breadcrumb {
  label: ReactNode
  /** Omit for the current page. */
  to?: string
}

export interface PageHeaderProps {
  title: ReactNode
  description?: ReactNode
  /** Right-aligned actions; put the primary action last. */
  actions?: ReactNode
  breadcrumbs?: readonly Breadcrumb[]
  /** Element next to the title (status badge, kind badge...). */
  meta?: ReactNode
  /** Icon/visual before the title (asset icon...). */
  leading?: ReactNode
  /**
   * Browser tab title. Defaults to `title` when it is a string; pass a string
   * when `title` is a node.
   */
  documentTitle?: string
  className?: string
}

/** Top of every page: breadcrumbs, title, description and actions. */
export function PageHeader({
  title,
  description,
  actions,
  breadcrumbs,
  meta,
  leading,
  documentTitle,
  className,
}: PageHeaderProps) {
  const { t } = useTranslation()
  useDocumentTitle(documentTitle ?? (typeof title === 'string' ? title : undefined))
  return (
    <header className={cn('flex flex-col gap-3 pb-5', className)}>
      {breadcrumbs && breadcrumbs.length > 0 ? (
        <nav aria-label={t('layout:breadcrumbs')}>
          <ol className="flex flex-wrap items-center gap-1 text-xs text-fg-subtle">
            {breadcrumbs.map((crumb, i) => (
              <Fragment key={i}>
                {i > 0 ? <ChevronRight aria-hidden className="size-3 text-fg-faint" /> : null}
                <li className="min-w-0">
                  {crumb.to ? (
                    <Link
                      to={crumb.to}
                      className="truncate rounded-xs transition-colors hover:text-fg"
                    >
                      {crumb.label}
                    </Link>
                  ) : (
                    <span aria-current="page" className="truncate text-fg-muted">
                      {crumb.label}
                    </span>
                  )}
                </li>
              </Fragment>
            ))}
          </ol>
        </nav>
      ) : null}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div className="flex min-w-0 items-start gap-3">
          {leading ? <div className="mt-0.5 shrink-0">{leading}</div> : null}
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <h1 className="truncate text-2xl font-display text-fg">{title}</h1>
              {meta}
            </div>
            {description ? (
              <p className="mt-1 max-w-3xl text-sm text-fg-subtle">{description}</p>
            ) : null}
          </div>
        </div>
        {actions ? (
          <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>
        ) : null}
      </div>
    </header>
  )
}
