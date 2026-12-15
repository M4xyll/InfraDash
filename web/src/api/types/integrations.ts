/** docs/api.md §8 "Integrations". */
import type { Timestamp, Uuid } from './common'

export type IntegrationFieldType =
  'string' | 'url' | 'number' | 'boolean' | 'select' | 'password' | 'string_list' | 'textarea'

export interface IntegrationField {
  key: string
  label: string
  type: IntegrationFieldType
  required: boolean
  secret: boolean
  default?: unknown
  options?: { value: string; label: string }[]
  help?: string
  placeholder?: string
}

export type IntegrationCategory = 'hypervisor' | 'ddos'

export interface IntegrationType {
  type: string
  category: IntegrationCategory
  name: string
  description: string
  fields: IntegrationField[]
  supports_sync: boolean
  supports_webhook: boolean
}

export type IntegrationStatus = 'pending' | 'ok' | 'error' | 'disabled'

export interface Integration {
  id: Uuid
  type: string
  name: string
  config: Record<string, unknown>
  secret_fields_set: string[]
  enabled: boolean
  sync_interval_seconds: number
  status: IntegrationStatus
  last_sync_at: Timestamp | null
  last_error: string
  /** For inbound webhook types. */
  webhook_url: string | null
  created_at: Timestamp
  updated_at: Timestamp
}

/** `POST /integrations`. */
export interface CreateIntegrationRequest {
  type: string
  name: string
  config: Record<string, unknown>
  secrets?: Record<string, string>
  enabled?: boolean
  sync_interval_seconds?: number
}

/** `PATCH /integrations/{id}` (secrets semantics as notification channels). */
export type UpdateIntegrationRequest = Partial<Omit<CreateIntegrationRequest, 'type'>>
