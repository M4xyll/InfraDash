import { Save } from 'lucide-react'
import { useWatch } from 'react-hook-form'

import {
  Form,
  FormByteSizeField,
  FormCheckboxField,
  FormComboboxField,
  FormError,
  FormKeyValueField,
  FormNumberField,
  FormPasswordField,
  FormRadioGroupField,
  FormSelectField,
  FormSwitchField,
  FormTagsField,
  FormTextareaField,
  FormTextField,
  SubmitButton,
  useZodForm,
  zs,
} from '@/components/forms'
import { notify } from '@/components/ui/toast'
import { PasswordStrengthMeter } from '@/features/auth/components/PasswordStrengthMeter'
import { z } from '@/lib/zod'

import { Section, Specimen } from '../Section'

const schema = z.object({
  name: zs.requiredString(64),
  ip: zs.ip(),
  password: z.string().min(12, 'auth:validation.passwordTooShort'),
  cpu: zs.nullableNumber({ min: 1, max: 512, int: true }),
  disk: zs.nullableNumber({ min: 0 }),
  os: z.string(),
  location: z.string().nullable(),
  source: z.enum(['agent', 'manual', 'proxmox']),
  notes: zs.optionalString(2000),
  tags: zs.tags(),
  attributes: zs.attributes(),
  monitored: z.boolean(),
  maintenance: z.boolean(),
})

const LOCATIONS = [
  { value: 'par2', label: 'Paris DC2', description: 'Datacenter' },
  { value: 'gra', label: 'Gravelines', description: 'Datacenter' },
  { value: 'home', label: 'Homelab', description: 'Room' },
]

/** Every bound form field, validated by zod. */
export function Forms() {
  const form = useZodForm(schema, {
    defaultValues: {
      name: 'pve-par-03',
      ip: '203.0.113.',
      password: '',
      cpu: 32,
      disk: 2 * 1024 ** 4,
      os: 'debian',
      location: 'par2',
      source: 'agent',
      notes: '',
      tags: ['proxmox', 'prod'],
      attributes: { rack: 'B07', contract: 'OVH-4821' },
      monitored: true,
      maintenance: false,
    },
  })
  const password = useWatch({ control: form.control, name: 'password' })
  return (
    <Section
      id="forms"
      title="Forms"
      description="react-hook-form + zod. Validation messages are i18n keys; 422 responses map onto fields with applyApiErrorToForm."
    >
      <Specimen title="Add server (demo, nothing is sent)">
        <Form
          form={form}
          onSubmit={(values) => {
            notify.success('Server saved', `${values.name} would be created.`)
          }}
          className="grid gap-x-6 gap-y-5 md:grid-cols-2"
        >
          <FormError />
          <FormTextField name="name" label="Name" required />
          <FormTextField name="ip" label="Primary IP" description="IPv4 or IPv6" mono required />
          <FormNumberField name="cpu" label="CPU cores" suffix="cores" />
          <FormByteSizeField name="disk" label="Disk" />
          <FormSelectField
            name="os"
            label="Operating system"
            options={[
              { value: 'debian', label: 'Debian 13' },
              { value: 'ubuntu', label: 'Ubuntu 26.04' },
              { value: 'proxmox', label: 'Proxmox VE 9' },
            ]}
          />
          <FormComboboxField
            name="location"
            label="Location"
            options={LOCATIONS}
            clearable
            placeholder="Select a location"
          />
          <FormPasswordField
            name="password"
            label="Root password"
            below={<PasswordStrengthMeter password={password} className="mt-1" />}
          />
          <FormRadioGroupField
            name="source"
            label="Source"
            variant="cards"
            orientation="horizontal"
            options={[
              { value: 'agent', label: 'Agent', description: 'Live metrics' },
              { value: 'manual', label: 'Manual', description: 'Static entry' },
              { value: 'proxmox', label: 'Proxmox', description: 'API sync' },
            ]}
          />
          <FormTagsField
            name="tags"
            label="Tags"
            suggestions={['prod', 'staging', 'proxmox', 'backup', 'edge']}
          />
          <FormKeyValueField name="attributes" label="Attributes" />
          <FormTextareaField name="notes" label="Notes" className="md:col-span-2" />
          <div className="flex flex-col gap-3">
            <FormSwitchField
              name="monitored"
              label="Monitor this server"
              description="Ping every 30 s"
            />
            <FormCheckboxField
              name="maintenance"
              label="In maintenance"
              description="Silences alerts"
            />
          </div>
          <div className="flex items-end justify-end md:col-span-2">
            <SubmitButton icon={<Save />}>Save server</SubmitButton>
          </div>
        </Form>
      </Specimen>
    </Section>
  )
}
