import '@/i18n'

import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useMemo } from 'react'
import { describe, expect, it, vi } from 'vitest'

import { ApiError } from '@/api/errors'
import { Form } from '@/components/forms/Form'
import { useZodForm } from '@/components/forms/useZodForm'

import {
  buildConfigPayload,
  buildDefaultValues,
  buildErrorFieldMap,
  buildSchemaFormSchema,
} from '../../schema/fieldSchema'
import { credentialRetarget } from '../../schema/retarget'
import { buildSecretsPatch } from '../../schema/secrets'
import type { SchemaContext, SchemaField, SchemaFormValues } from '../../schema/types'

import { SchemaFormFields } from './SchemaFormFields'

/** One field of every type the server can declare, plus a type this UI does not know. */
const FIELDS: SchemaField[] = [
  { key: 'base_url', label: 'API URL', type: 'url', required: true, secret: false },
  { key: 'token_id', label: 'Token ID', type: 'string', required: true, secret: false },
  { key: 'token_secret', label: 'Token secret', type: 'password', required: true, secret: true },
  {
    key: 'verify_tls',
    label: 'Verify TLS',
    type: 'boolean',
    required: false,
    secret: false,
    default: true,
  },
  { key: 'port', label: 'Port', type: 'number', required: false, secret: false },
  {
    key: 'endpoint',
    label: 'Endpoint',
    type: 'select',
    required: true,
    secret: false,
    default: 'ovh-eu',
    options: [
      { value: 'ovh-eu', label: 'Europe' },
      { value: 'ovh-ca', label: 'Canada' },
    ],
  },
  { key: 'ip_blocks', label: 'IP blocks', type: 'string_list', required: false, secret: false },
  { key: 'notes', label: 'Notes', type: 'textarea', required: false, secret: false },
  { key: 'headers', label: 'Headers', type: 'textarea', required: false, secret: true },
  {
    key: 'region',
    label: 'Region',
    type: 'future_type' as SchemaField['type'],
    required: false,
    secret: false,
  },
]

interface Payload {
  config: Record<string, unknown>
  secrets: Record<string, string> | undefined
}

function Harness({
  ctx,
  stored,
  onPayload,
}: {
  ctx: SchemaContext
  stored?: Record<string, unknown>
  onPayload: (payload: Payload) => void
}) {
  const schema = useMemo(() => buildSchemaFormSchema(FIELDS, ctx), [ctx])
  const form = useZodForm(schema, { defaultValues: buildDefaultValues(FIELDS, ctx, stored) })
  // Same payload rules as the integration sheet (integrationForm.ts).
  const submit = (values: SchemaFormValues) =>
    onPayload({
      config: buildConfigPayload(FIELDS, values.config, ctx),
      secrets: buildSecretsPatch(
        FIELDS,
        values.secrets,
        ctx,
        credentialRetarget(FIELDS, ctx, values.config).secrets,
      ),
    })
  return (
    <Form form={form} onSubmit={submit} errorOptions={{ fieldMap: buildErrorFieldMap(FIELDS) }}>
      <SchemaFormFields fields={FIELDS} ctx={ctx} />
      <button type="submit">Save</button>
    </Form>
  )
}

const CREATE: SchemaContext = { mode: 'create', configuredSecrets: [] }
const EDIT: SchemaContext = { mode: 'edit', configuredSecrets: ['token_secret', 'headers'] }

describe('SchemaFormFields', () => {
  it('renders the control each field type calls for', () => {
    render(<Harness ctx={CREATE} onPayload={vi.fn()} />)
    expect(screen.getByLabelText(/API URL/)).toHaveAttribute('type', 'url')
    expect(screen.getByLabelText<HTMLInputElement>(/Token ID/).type).toBe('text')
    expect(screen.getByLabelText(/Token secret/)).toHaveAttribute('type', 'password')
    expect(screen.getByRole('switch', { name: /Verify TLS/ })).toBeChecked()
    expect(screen.getByLabelText(/Port/)).toHaveAttribute('inputmode', 'decimal')
    expect(screen.getByRole('combobox', { name: /Endpoint/ })).toHaveTextContent('Europe')
    expect(screen.getByLabelText(/IP blocks/).tagName).toBe('TEXTAREA')
    expect(screen.getByLabelText(/Notes/).tagName).toBe('TEXTAREA')
    // A secret textarea stays a textarea (multi-line "Name: value" headers).
    expect(screen.getByLabelText(/Headers/).tagName).toBe('TEXTAREA')
    // Unknown future types degrade to a plain text input.
    const region = screen.getByLabelText<HTMLInputElement>(/Region/)
    expect(region.tagName).toBe('INPUT')
    expect(region.type).toBe('text')
  })

  it('blocks submission until required fields are valid, then builds the payload', async () => {
    const user = userEvent.setup()
    const onPayload = vi.fn()
    render(<Harness ctx={CREATE} onPayload={onPayload} />)

    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(onPayload).not.toHaveBeenCalled()
    expect(screen.getAllByText('Required').length).toBeGreaterThanOrEqual(3)

    await user.type(screen.getByLabelText(/API URL/), 'pve.example.com')
    await user.type(screen.getByLabelText(/Token ID/), 'infradash@pve!sync')
    await user.type(screen.getByLabelText(/Token secret/), 's3cret')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(screen.getByText(/Enter a URL starting with http/)).toBeInTheDocument()
    expect(onPayload).not.toHaveBeenCalled()

    await user.clear(screen.getByLabelText(/API URL/))
    await user.type(screen.getByLabelText(/API URL/), 'https://pve.example.com:8006')
    await user.type(screen.getByLabelText(/IP blocks/), '203.0.113.0/24{Enter}198.51.100.0/24')
    await user.click(screen.getByRole('button', { name: 'Save' }))

    expect(onPayload).toHaveBeenCalledWith({
      config: {
        base_url: 'https://pve.example.com:8006',
        token_id: 'infradash@pve!sync',
        verify_tls: true,
        endpoint: 'ovh-eu',
        ip_blocks: ['203.0.113.0/24', '198.51.100.0/24'],
      },
      secrets: { token_secret: 's3cret' },
    })
  })

  it('keeps, replaces and clears stored secrets with PATCH semantics', async () => {
    const user = userEvent.setup()
    const onPayload = vi.fn()
    render(
      <Harness
        ctx={EDIT}
        stored={{ base_url: 'https://pve:8006', token_id: 'a@pve!b', endpoint: 'ovh-ca' }}
        onPayload={onPayload}
      />,
    )

    // Stored secrets show their state, never a value.
    expect(screen.getAllByText('Configured')).toHaveLength(2)
    expect(screen.queryByLabelText(/Token secret/, { selector: 'input' })).not.toBeInTheDocument()

    // Unchanged: nothing secret is sent.
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(onPayload).toHaveBeenLastCalledWith(expect.objectContaining({ secrets: undefined }))

    // A required secret can be replaced but not removed; an optional one can be removed.
    const tokenGroup = screen.getByRole('group', { name: /Token secret/ })
    expect(tokenGroup).not.toHaveTextContent('Remove')
    await user.click(screen.getByRole('button', { name: 'Remove' }))
    expect(screen.getByText('Will be removed when you save')).toBeInTheDocument()
    await user.click(screen.getAllByRole('button', { name: 'Replace' })[0]!)
    await user.type(screen.getByLabelText(/Token secret/), 'rotated')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(onPayload).toHaveBeenLastCalledWith(
      expect.objectContaining({ secrets: { token_secret: 'rotated', headers: '' } }),
    )

    // "Keep current value" goes back to omitting the secret.
    await user.click(screen.getByRole('button', { name: 'Keep current value' }))
    await user.click(screen.getByRole('button', { name: 'Undo' }))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(onPayload).toHaveBeenLastCalledWith(expect.objectContaining({ secrets: undefined }))
  })

  it('asks for stored secrets again while the API URL differs from the stored one', async () => {
    const user = userEvent.setup()
    const onPayload = vi.fn()
    const stored = { base_url: 'https://pve:8006', token_id: 'a@pve!b', endpoint: 'ovh-ca' }
    render(
      <Harness ctx={{ ...EDIT, storedConfig: stored }} stored={stored} onPayload={onPayload} />,
    )
    expect(screen.getAllByText('Configured')).toHaveLength(2)

    const url = screen.getByLabelText(/API URL/)
    await user.clear(url)
    await user.type(url, 'https://elsewhere:8006')
    // Both stored secrets turn into required inputs that cannot be kept.
    expect(screen.queryByText('Configured')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Keep current value' })).not.toBeInTheDocument()
    expect(screen.getAllByText(/API URL changed: enter this secret again/)).toHaveLength(2)

    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(onPayload).not.toHaveBeenCalled()
    expect(
      screen.getAllByText('Enter this secret again: the address it is sent to changed.'),
    ).toHaveLength(2)

    await user.type(screen.getByLabelText(/Token secret/), 'same-secret')
    await user.type(screen.getByLabelText(/Headers/), 'X-Key: k')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(onPayload).toHaveBeenLastCalledWith(
      expect.objectContaining({
        config: expect.objectContaining({ base_url: 'https://elsewhere:8006' }) as unknown,
        secrets: { token_secret: 'same-secret', headers: 'X-Key: k' },
      }),
    )

    // Back to the stored URL: "leave empty to keep" again, nothing secret sent.
    await user.clear(url)
    await user.type(url, 'https://pve:8006')
    expect(screen.getAllByText('Configured')).toHaveLength(2)
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(onPayload).toHaveBeenLastCalledWith(expect.objectContaining({ secrets: undefined }))
  })

  it('shows the server\'s "provide again" errors under the secret and URL fields', async () => {
    const user = userEvent.setup()
    // E.g. a destination field only the server knows about: it answers 422.
    const onPayload = vi.fn(() => {
      throw new ApiError(422, 'validation_failed', 'Validation failed', {
        'secrets.token_secret': 'must be provided again when config.base_url changes',
        'config.base_url': 'must be an absolute http(s) URL',
      })
    })
    render(
      <Harness
        ctx={EDIT}
        stored={{ base_url: 'https://pve:8006', token_id: 'a@pve!b' }}
        onPayload={onPayload}
      />,
    )
    await user.click(screen.getByRole('button', { name: 'Save' }))
    // The stored secret's Field (label, "Configured" group, error) holds the message.
    const secretField = screen.getByRole('group', { name: /Token secret/ }).parentElement
    expect(secretField).toHaveTextContent('must be provided again when config.base_url changes')
    expect(screen.getByLabelText(/API URL/)).toHaveAccessibleDescription(
      /must be an absolute http\(s\) URL/,
    )
  })
})
