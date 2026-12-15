import { TriangleAlert } from 'lucide-react'
import { useId, useState, type ReactNode } from 'react'
import { Trans, useTranslation } from 'react-i18next'

import { Button } from './Button'
import { Dialog, DialogContent, DialogFooter } from './Dialog'
import { Field } from './Field'
import { Input } from './Input'

export interface ConfirmDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: ReactNode
  description?: ReactNode
  /** Button label, named after the action ("Delete server"). */
  confirmLabel: ReactNode
  cancelLabel?: ReactNode
  tone?: 'danger' | 'default'
  /**
   * Typed confirmation: the user must type this exact text (usually the
   * resource name) before confirming. Use for irreversible actions.
   */
  confirmationText?: string
  /** May return a promise: the dialog shows a spinner and closes on success. */
  onConfirm: () => unknown
  /** External loading flag (e.g. mutation.isPending). */
  loading?: boolean
  children?: ReactNode
}

/** Confirmation for destructive or consequential actions. */
export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  cancelLabel,
  tone = 'danger',
  confirmationText,
  onConfirm,
  loading,
  children,
}: ConfirmDialogProps) {
  const { t } = useTranslation()
  const [typed, setTyped] = useState('')
  const [pending, setPending] = useState(false)
  const inputId = useId()
  const busy = pending || Boolean(loading)
  const matches = !confirmationText || typed.trim() === confirmationText

  const handleOpenChange = (next: boolean) => {
    if (busy) return
    if (!next) setTyped('')
    onOpenChange(next)
  }

  const confirm = async () => {
    if (!matches || busy) return
    try {
      setPending(true)
      await onConfirm()
      setTyped('')
      onOpenChange(false)
    } catch {
      // Errors are surfaced by the mutation's toast; keep the dialog open.
    } finally {
      setPending(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent
        size="sm"
        title={title}
        description={description}
        role="alertdialog"
        onOpenAutoFocus={(e) => {
          // Typed confirmation: start in the input; otherwise Radix focuses Cancel first.
          const input = confirmationText ? document.getElementById(inputId) : null
          if (input) {
            e.preventDefault()
            input.focus()
          }
        }}
        icon={tone === 'danger' ? <TriangleAlert className="text-down" /> : undefined}
      >
        <form
          id={`${inputId}-form`}
          onSubmit={(e) => {
            e.preventDefault()
            void confirm()
          }}
          className="flex flex-col gap-3"
        >
          {children}
          {confirmationText ? (
            <Field
              id={inputId}
              label={
                <span className="font-normal text-fg-muted">
                  <Trans
                    i18nKey="common:confirm.typeToConfirm"
                    values={{ text: confirmationText }}
                    components={{
                      code: <code className="rounded-xs bg-surface-2 px-1 font-mono text-fg" />,
                    }}
                  />
                </span>
              }
            >
              <Input
                value={typed}
                onChange={(e) => setTyped(e.target.value)}
                autoComplete="off"
                spellCheck={false}
                mono
              />
            </Field>
          ) : null}
        </form>
        <DialogFooter className="-mx-5 mt-5 -mb-5">
          <Button variant="ghost" onClick={() => handleOpenChange(false)} disabled={busy}>
            {cancelLabel ?? t('common:actions.cancel')}
          </Button>
          <Button
            type="submit"
            form={`${inputId}-form`}
            variant={tone === 'danger' ? 'danger' : 'primary'}
            disabled={!matches}
            loading={busy}
          >
            {confirmLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
