/**
 * `onOpenAutoFocus` handler of dialogs and sheets holding a form: focuses the
 * form's first text field instead of the header's close button.
 */
export function focusFirstField(formId: string) {
  return (event: Event) => {
    const field = document
      .getElementById(formId)
      ?.querySelector<HTMLElement>('input:not([type=hidden]):not([disabled]), textarea')
    if (!field) return
    event.preventDefault()
    field.focus()
  }
}
