import { ArrowRight, Terminal } from 'lucide-react'
import { useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import type { UseFormReturn } from 'react-hook-form'

import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormTextField } from '@/components/forms/FormTextField'
import { SubmitButton } from '@/components/forms/SubmitButton'
import { CodeBlock } from '@/components/ui/CodeBlock'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/Tabs'

import type { SetupTokenValues } from '../schemas'

const LOG_COMMANDS = {
  docker: 'docker logs infradash 2>&1 | grep "Setup token"',
  compose: 'docker compose logs infradash | grep "Setup token"',
  systemd: 'journalctl -u infradash --no-pager | grep "Setup token"',
} as const

type Runtime = keyof typeof LOG_COMMANDS

export interface TokenStepProps {
  form: UseFormReturn<SetupTokenValues, unknown, SetupTokenValues>
  onNext: () => void
}

/** Step 1: explain and collect the one-time setup token. */
export function TokenStep({ form, onNext }: TokenStepProps) {
  const { t } = useTranslation()
  const [runtime, setRuntime] = useState<Runtime>('docker')
  return (
    <Form form={form} onSubmit={onNext}>
      <div className="flex flex-col gap-3 rounded-lg border border-line-subtle bg-surface-2/50 p-4">
        <p className="flex items-center gap-2 text-sm font-medium text-fg">
          <Terminal className="size-4 text-fg-subtle" aria-hidden />
          {t('auth:setup.token.whereTitle')}
        </p>
        <Tabs value={runtime} onValueChange={(v) => setRuntime(v as Runtime)}>
          <TabsList aria-label={t('auth:setup.token.runtime')}>
            <TabsTrigger value="docker">Docker</TabsTrigger>
            <TabsTrigger value="compose">Compose</TabsTrigger>
            <TabsTrigger value="systemd">systemd</TabsTrigger>
          </TabsList>
          {(Object.keys(LOG_COMMANDS) as Runtime[]).map((key) => (
            <TabsContent key={key} value={key} className="pt-3">
              <CodeBlock code={LOG_COMMANDS[key]} prompt />
            </TabsContent>
          ))}
        </Tabs>
        <p className="text-xs text-fg-subtle">
          <Trans
            i18nKey="auth:setup.token.envHint"
            components={{
              code: (
                <code className="rounded-xs bg-surface-3 px-1 font-mono text-[0.7rem] text-fg-muted" />
              ),
            }}
          />
        </p>
      </div>
      <FormError />
      <FormTextField
        control={form.control}
        name="setup_token"
        label={t('auth:setup.token.label')}
        placeholder={t('auth:setup.token.placeholder')}
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        mono
        size="lg"
        required
      />
      <SubmitButton size="lg" iconEnd={<ArrowRight />} className="mt-1 w-full">
        {t('auth:setup.continue')}
      </SubmitButton>
    </Form>
  )
}
