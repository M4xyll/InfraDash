import { Eraser, Sparkles, Terminal } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { InstallCommands } from '@/api/types'
import { CodeBlock } from '@/components/ui/CodeBlock'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/Tabs'

type Tab = 'quick' | 'premium' | 'uninstall'

/**
 * The three commands returned with the token, one tab each. The install
 * commands feed the token to the script on stdin, which the note explains.
 * The premium installer is the default: it is the recommended one (progress,
 * service management, auto-detection), the quick bash one-liner stays one
 * switch away.
 */
export function InstallCommandTabs({ install }: { install: InstallCommands }) {
  const { t } = useTranslation('agents')
  const [tab, setTab] = useState<Tab>('premium')
  return (
    <Tabs value={tab} onValueChange={(v) => setTab(v as Tab)}>
      <TabsList aria-label={t('wizard.install.tabsLabel')}>
        <TabsTrigger value="quick" icon={<Terminal />}>
          {t('wizard.install.quick')}
        </TabsTrigger>
        <TabsTrigger value="premium" icon={<Sparkles />}>
          {t('wizard.install.premium')}
        </TabsTrigger>
        <TabsTrigger value="uninstall" icon={<Eraser />}>
          {t('wizard.install.uninstall')}
        </TabsTrigger>
      </TabsList>
      <TabsContent value="quick" className="flex flex-col gap-2 pt-3">
        <p className="text-sm text-fg-subtle">{t('wizard.install.quickHelp')}</p>
        <CodeBlock code={install.command} prompt copyLabel={t('wizard.install.copyCommand')} />
        <p className="text-xs text-fg-faint">{t('wizard.install.tokenPrivacy')}</p>
      </TabsContent>
      <TabsContent value="premium" className="flex flex-col gap-2 pt-3">
        <p className="text-sm text-fg-subtle">{t('wizard.install.premiumHelp')}</p>
        <CodeBlock
          code={install.premium_command}
          prompt
          copyLabel={t('wizard.install.copyCommand')}
        />
        <p className="text-xs text-fg-faint">{t('wizard.install.tokenPrivacy')}</p>
        <p className="text-xs text-fg-faint">{t('wizard.install.premiumFallback')}</p>
      </TabsContent>
      <TabsContent value="uninstall" className="flex flex-col gap-2 pt-3">
        <p className="text-sm text-fg-subtle">{t('wizard.install.uninstallHelp')}</p>
        <CodeBlock
          code={install.uninstall_command}
          prompt
          copyLabel={t('wizard.install.copyCommand')}
        />
      </TabsContent>
    </Tabs>
  )
}
