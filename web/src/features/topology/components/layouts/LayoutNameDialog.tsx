import { LayoutTemplate } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormSwitchField } from '@/components/forms/FormSwitchField'
import { FormTextField } from '@/components/forms/FormTextField'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent } from '@/components/ui/Dialog'

import { layoutNameSchema, type LayoutNameValues } from '../../lib/layoutSchema'

export interface LayoutNameDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** create: name + "default" switch; rename: name only. */
  mode: 'create' | 'rename'
  initialName?: string
  /** Suggest "default" for the very first layout. */
  initialDefault?: boolean
  /** Throw to keep the dialog open (422 details land on the fields). */
  onSubmit: (values: LayoutNameValues) => Promise<unknown>
}

/**
 * Names a layout: "Save as new layout" and "Rename". Give it a new `key`
 * each time it opens so the form starts from the initial values while the
 * closing animation still plays.
 */
export function LayoutNameDialog({ open, onOpenChange, ...props }: LayoutNameDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <LayoutNameContent {...props} onDone={() => onOpenChange(false)} />
    </Dialog>
  )
}

function LayoutNameContent({
  mode,
  initialName = '',
  initialDefault = false,
  onSubmit,
  onDone,
}: Omit<LayoutNameDialogProps, 'open' | 'onOpenChange'> & { onDone: () => void }) {
  const { t } = useTranslation('topology')
  const formId = useId()
  const form = useZodForm(layoutNameSchema, {
    defaultValues: { name: initialName, is_default: initialDefault },
  })
  const create = mode === 'create'

  return (
    <DialogContent
      size="sm"
      icon={<LayoutTemplate />}
      title={create ? t('layouts.dialog.createTitle') : t('layouts.dialog.renameTitle')}
      description={create ? t('layouts.dialog.createDescription') : undefined}
      onOpenAutoFocus={(event) => {
        event.preventDefault()
        form.setFocus('name', { shouldSelect: true })
      }}
      footer={
        <>
          <Button variant="ghost" onClick={onDone}>
            {t('common:actions.cancel')}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            loading={form.formState.isSubmitting}
          >
            {create ? t('layouts.dialog.createSubmit') : t('layouts.dialog.renameSubmit')}
          </Button>
        </>
      }
    >
      <Form
        id={formId}
        form={form}
        onSubmit={async (values) => {
          await onSubmit(values)
          onDone()
        }}
      >
        <FormError />
        <FormTextField
          control={form.control}
          name="name"
          label={t('layouts.dialog.name')}
          placeholder={t('layouts.dialog.namePlaceholder')}
          autoComplete="off"
          maxLength={128}
          required
        />
        {create ? (
          <FormSwitchField
            control={form.control}
            name="is_default"
            label={t('layouts.dialog.default')}
            description={t('layouts.dialog.defaultHint')}
          />
        ) : null}
      </Form>
    </DialogContent>
  )
}
