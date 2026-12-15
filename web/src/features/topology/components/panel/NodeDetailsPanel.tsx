import { ArrowUpRight, Crosshair, X } from 'lucide-react'
import { useCallback, useEffect, useEffectEvent, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { IPAddress } from '@/components/data/IPAddress'
import { KeyValueGrid, type KeyValueItem } from '@/components/data/KeyValueGrid'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TagList } from '@/components/data/TagList'
import { Bitrate } from '@/components/data/Units'
import { Button } from '@/components/ui/Button'
import { IconButton } from '@/components/ui/IconButton'
import { cn } from '@/lib/cn'

import { ASSET_TYPES } from '../../lib/constants'
import { detailPathOf } from '../../lib/nodeLinks'
import { selectModel } from '../../state/selectors'
import { useTopologyStore, useTopologyStoreApi } from '../../state/storeContext'
import type { TopologyState } from '../../state/topologyStore'
import { UsageMini } from '../nodes/UsageMini'
import { NodeLiveStats } from './NodeLiveStats'
import { NodeRelations } from './NodeRelations'
import { NodeTypeIcon } from './NodeTypeIcon'

/** Id of the only selected node (null for none or a multi-selection). */
const selectSelectedId = (s: TopologyState): string | null => {
  let id: string | null = null
  for (const node of s.nodes) {
    if (!node.selected) continue
    if (id !== null) return null
    id = node.id
  }
  return id
}

/**
 * Floating summary of the selected node: status, addresses, live metrics,
 * relations and a link to its page. A card on the right on desktop, a
 * bottom sheet-like card on phones.
 */
export function NodeDetailsPanel({ onFocus }: { onFocus: (id: string) => void }) {
  const { t } = useTranslation('topology')
  const store = useTopologyStoreApi()
  const selectedId = useTopologyStore(selectSelectedId)
  const selectData = useCallback(
    (s: TopologyState) => (selectedId ? s.nodes.find((n) => n.id === selectedId)?.data : undefined),
    [selectedId],
  )
  const data = useTopologyStore(selectData)
  const model = useTopologyStore(selectModel)
  const panelRef = useRef<HTMLElement>(null)

  // Escape inside the panel closes it and hands focus back to the node.
  const onEscape = useEffectEvent(() => {
    if (!selectedId) return
    store.selectOnly(null)
    document
      .querySelector<HTMLElement>(`.react-flow__node[data-id="${CSS.escape(selectedId)}"]`)
      ?.focus()
  })
  const open = Boolean(data && model)
  useEffect(() => {
    const panel = panelRef.current
    if (!open || !panel) return
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      event.stopPropagation()
      onEscape()
    }
    panel.addEventListener('keydown', onKeyDown)
    return () => panel.removeEventListener('keydown', onKeyDown)
  }, [open])

  if (!data || !model) return null

  const node = data.topo
  const isAsset = ASSET_TYPES.has(node.type)
  const path = detailPathOf(node)
  const close = () => store.selectOnly(null)

  const facts: KeyValueItem[] = []
  if (node.data.primary_ip) {
    facts.push({ label: t('panel.address'), value: <IPAddress value={node.data.primary_ip} /> })
  }
  if (node.data.subtype) facts.push({ label: t('panel.subtype'), value: node.data.subtype })
  if (node.type === 'server' && node.data.capacity_mbps) {
    facts.push({ label: t('panel.capacity'), value: <Bitrate mbps={node.data.capacity_mbps} /> })
  }
  if (data.agentOnline !== null) {
    facts.push({
      label: t('panel.agent'),
      value: (
        <StatusBadge
          kind="agent"
          status={data.agentOnline ? 'online' : 'offline'}
          variant="plain"
        />
      ),
    })
  }

  return (
    <aside
      ref={panelRef}
      aria-label={t('panel.label', { name: node.label })}
      className={cn(
        'absolute z-raised flex animate-pop-in flex-col overflow-hidden rounded-xl border border-line bg-surface-1/95 shadow-lg backdrop-blur-md',
        'inset-x-2 bottom-2 max-h-[55%] sm:inset-x-auto sm:top-3 sm:right-3 sm:bottom-auto sm:max-h-[calc(100%-1.5rem)] sm:w-80',
      )}
    >
      <header className="flex items-start gap-3 border-b border-line-subtle px-4 py-3">
        <NodeTypeIcon node={node} status={data.status} />
        <div className="min-w-0 flex-1">
          <h2 className="truncate text-md font-display text-fg">{node.label}</h2>
          <p className="truncate text-xs text-fg-subtle">
            {node.sublabel
              ? t('panel.subtitle', { kind: t(`nodeType.${node.type}`), detail: node.sublabel })
              : t(`nodeType.${node.type}`)}
          </p>
          {data.status ? <StatusBadge status={data.status} className="mt-1.5" /> : null}
        </div>
        <IconButton size="sm" label={t('common:actions.close')} icon={<X />} onClick={close} />
      </header>

      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-3">
        {facts.length > 0 ? <KeyValueGrid items={facts} columns={1} /> : null}
        {node.data.tags && node.data.tags.length > 0 ? <TagList tags={node.data.tags} /> : null}
        {isAsset ? <NodeLiveStats node={node} /> : null}
        {node.type === 'storage_pool' || node.type === 'backup_target' ? (
          <section className="flex flex-col gap-1.5">
            <h3 className="text-xs font-medium text-fg-subtle">{t('metrics.usage')}</h3>
            <UsageMini pct={node.data.usage_pct} />
          </section>
        ) : null}
        <NodeRelations node={node} model={model} onFocus={onFocus} />
      </div>

      <footer className="flex items-center gap-2 border-t border-line-subtle px-4 py-2.5">
        <Button size="sm" variant="ghost" icon={<Crosshair />} onClick={() => onFocus(node.id)}>
          {t('panel.center')}
        </Button>
        {path ? (
          <Button size="sm" variant="secondary" asChild className="ml-auto">
            <Link to={path}>
              {isAsset ? t('panel.openAsset') : t('panel.open')}
              <ArrowUpRight aria-hidden />
            </Link>
          </Button>
        ) : null}
      </footer>
    </aside>
  )
}
