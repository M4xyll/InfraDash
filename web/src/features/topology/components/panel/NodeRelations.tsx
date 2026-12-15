import { CornerLeftUp } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { TopoNode } from '@/api/types'
import { StatusDot } from '@/components/data/StatusDot'
import { formatNumber } from '@/lib/format'

import type { GraphModel } from '../../lib/model'

const MAX_CHILDREN = 8

/** Parent and direct children of a node; each entry moves the camera to it. */
export function NodeRelations({
  node,
  model,
  onFocus,
}: {
  node: TopoNode
  model: GraphModel
  onFocus: (id: string) => void
}) {
  const { t } = useTranslation('topology')
  const parentId = model.parentOf.get(node.id) ?? null
  const parent = parentId ? model.byId.get(parentId) : undefined
  const childIds = model.childrenOf.get(node.id) ?? []
  const children = childIds
    .slice(0, MAX_CHILDREN)
    .map((id) => model.byId.get(id))
    .filter((child): child is TopoNode => child !== undefined)
  if (!parent && childIds.length === 0) return null

  return (
    <section className="flex flex-col gap-2">
      {parent ? (
        <button
          type="button"
          onClick={() => onFocus(parent.id)}
          className="flex items-center gap-2 rounded-md px-1.5 py-1 text-left text-xs text-fg-muted transition-colors hover:bg-surface-2 hover:text-fg"
        >
          <CornerLeftUp aria-hidden className="size-3.5 text-fg-subtle" />
          <span className="text-fg-subtle">{t(`nodeType.${parent.type}`)}</span>
          <span className="truncate font-medium text-fg">{parent.label}</span>
        </button>
      ) : null}
      {childIds.length > 0 ? (
        <div>
          <h3 className="mb-1 text-xs font-medium text-fg-subtle">
            {t('panel.children', { count: childIds.length })}
          </h3>
          <ul className="flex flex-col">
            {children.map((child) => (
              <li key={child.id}>
                <button
                  type="button"
                  onClick={() => onFocus(child.id)}
                  className="flex w-full items-center gap-2 rounded-md px-1.5 py-1 text-left text-xs transition-colors hover:bg-surface-2"
                >
                  {child.status ? (
                    <StatusDot status={child.status} size="sm" />
                  ) : (
                    <span aria-hidden className="size-1.5 shrink-0" />
                  )}
                  <span className="min-w-0 flex-1 truncate text-fg">{child.label}</span>
                  <span className="shrink-0 text-2xs text-fg-subtle">
                    {t(`nodeType.${child.type}`)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          {childIds.length > MAX_CHILDREN ? (
            <p className="px-1.5 pt-1 text-2xs text-fg-subtle">
              {t('panel.moreChildren', {
                count: childIds.length - MAX_CHILDREN,
                value: formatNumber(childIds.length - MAX_CHILDREN),
              })}
            </p>
          ) : null}
        </div>
      ) : null}
    </section>
  )
}
