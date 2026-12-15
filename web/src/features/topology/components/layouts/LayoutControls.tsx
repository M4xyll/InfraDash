import { useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'

import type { TopologyLayout } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import type { LayoutManager } from '../../hooks/useLayoutManager'
import { selectDirty } from '../../state/selectors'
import { useTopologyStore } from '../../state/storeContext'
import { LayoutMenu } from './LayoutMenu'
import { LayoutNameDialog } from './LayoutNameDialog'
import { SaveControls } from './SaveControls'

type DialogState =
  | { kind: 'create' }
  | { kind: 'rename'; layout: TopologyLayout }
  | { kind: 'delete'; layout: TopologyLayout }
  | { kind: 'discard'; target: string | null }

export interface LayoutControlsProps {
  manager: LayoutManager
  canWrite: boolean
  /** False while there is nothing to save (loading, empty map). */
  ready: boolean
  autosave: boolean
  onAutosaveChange: (value: boolean) => void
}

/** Layout menu + save button, with their dialogs (name, delete, discard changes). */
export function LayoutControls({
  manager,
  canWrite,
  ready,
  autosave,
  onAutosaveChange,
}: LayoutControlsProps) {
  const { t } = useTranslation('topology')
  const dirty = useTopologyStore(selectDirty)
  const [dialog, setDialog] = useState<DialogState | null>(null)
  const [open, setOpen] = useState(false)
  const [session, setSession] = useState(0)
  const { active } = manager

  const show = (next: DialogState) => {
    setDialog(next)
    setSession((n) => n + 1)
    setOpen(true)
  }
  const onOpenChange = (next: boolean) => setOpen(next)

  const requestSelect = (id: string | null) => {
    if (id === (active?.id ?? null)) return
    if (canWrite && dirty) show({ kind: 'discard', target: id })
    else manager.select(id)
  }

  return (
    <>
      <LayoutMenu
        layouts={manager.layouts}
        active={active}
        canWrite={canWrite}
        autosave={autosave}
        onAutosaveChange={onAutosaveChange}
        onSelect={requestSelect}
        onCreate={() => show({ kind: 'create' })}
        onRename={(layout) => show({ kind: 'rename', layout })}
        onSetDefault={(layout) => void manager.setDefault(layout)}
        onDelete={(layout) => show({ kind: 'delete', layout })}
      />
      <SaveControls
        canWrite={canWrite}
        ready={ready}
        hasActive={active !== null}
        dirty={dirty}
        saving={manager.saving}
        autosave={autosave}
        savedAt={manager.savedAt}
        onSave={() => (active ? void manager.save() : show({ kind: 'create' }))}
      />

      {dialog?.kind === 'create' || dialog?.kind === 'rename' ? (
        <LayoutNameDialog
          key={session}
          open={open}
          onOpenChange={onOpenChange}
          mode={dialog.kind}
          initialName={dialog.kind === 'rename' ? dialog.layout.name : ''}
          initialDefault={dialog.kind === 'create' && manager.layouts.length === 0}
          onSubmit={async (values) => {
            if (dialog.kind === 'rename') {
              await manager.rename(dialog.layout, values.name)
              notify.success(t('layouts.toast.renamed'))
            } else {
              await manager.saveAs(values.name, values.is_default)
              notify.success(t('layouts.toast.created', { name: values.name }))
            }
          }}
        />
      ) : null}

      {dialog?.kind === 'delete' ? (
        <ConfirmDialog
          open={open}
          onOpenChange={onOpenChange}
          title={t('layouts.deleteDialog.title')}
          description={
            <Trans
              t={t}
              i18nKey="layouts.deleteDialog.description"
              values={{ name: dialog.layout.name }}
              components={{ strong: <strong className="font-semibold text-fg" /> }}
            />
          }
          confirmLabel={t('layouts.deleteDialog.confirm')}
          onConfirm={() => manager.remove(dialog.layout)}
        />
      ) : null}

      {dialog?.kind === 'discard' ? (
        <ConfirmDialog
          open={open}
          onOpenChange={onOpenChange}
          tone="default"
          title={t('layouts.discardDialog.title')}
          description={t('layouts.discardDialog.description')}
          confirmLabel={t('layouts.discardDialog.confirm')}
          onConfirm={() => manager.select(dialog.target)}
        />
      ) : null}
    </>
  )
}
