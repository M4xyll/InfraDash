import '@/i18n'

import { render, screen } from '@testing-library/react'
import { useEffect } from 'react'
import { describe, expect, it } from 'vitest'

import { z } from '@/lib/zod'

import { Form } from './Form'
import { FormSwitchField } from './FormSwitchField'
import { useZodForm } from './useZodForm'

const schema = z.object({ config: z.object({ verify_tls: z.boolean() }) })

/** A form whose switch receives a server error, as applyApiErrorToForm sets it. */
function Harness({ error }: { error?: string }) {
  const form = useZodForm(schema, { defaultValues: { config: { verify_tls: false } } })
  useEffect(() => {
    if (error) form.setError('config.verify_tls', { type: 'server', message: error })
  }, [error, form])
  return (
    <Form form={form} onSubmit={() => undefined}>
      <FormSwitchField control={form.control} name="config.verify_tls" label="Verify TLS" />
    </Form>
  )
}

describe('FormSwitchField', () => {
  it('shows and announces the error of its field', async () => {
    render(<Harness error="can only be disabled when a certificate fingerprint is pinned" />)
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('can only be disabled when a certificate fingerprint is pinned')
    const control = screen.getByRole('switch', { name: 'Verify TLS' })
    expect(control).toHaveAttribute('aria-invalid', 'true')
    expect(control.getAttribute('aria-describedby')).toContain(alert.id)
  })

  it('renders no error region when the field is valid', () => {
    render(<Harness />)
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByRole('switch', { name: 'Verify TLS' })).not.toHaveAttribute('aria-invalid')
  })
})
