import { ArrowLeft, ArrowRight, ExternalLink, Plus, Terminal, Wand2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Button } from '@/components/ui/Button'

import type { WizardState } from '../../lib/wizard'

export interface WizardFooterProps {
  state: WizardState
  creating: boolean
  onClose: () => void
  onFinish: () => void
  onBack: () => void
  onNext: () => void
  onGenerate: () => void
  onReset: () => void
}

/** Actions of the current step; the primary one is always last. */
export function WizardFooter({
  state,
  creating,
  onClose,
  onFinish,
  onBack,
  onNext,
  onGenerate,
  onReset,
}: WizardFooterProps) {
  const { t } = useTranslation('agents')
  switch (state.step) {
    case 'target':
      return (
        <>
          <Button variant="ghost" onClick={onClose}>
            {t('common:actions.cancel')}
          </Button>
          <Button variant="primary" iconEnd={<ArrowRight />} onClick={onNext}>
            {t('wizard.next')}
          </Button>
        </>
      )
    case 'options':
      return (
        <>
          <Button variant="ghost" icon={<ArrowLeft />} onClick={onBack} disabled={creating}>
            {t('common:actions.back')}
          </Button>
          <Button variant="primary" icon={<Wand2 />} loading={creating} onClick={onGenerate}>
            {t('wizard.generate')}
          </Button>
        </>
      )
    case 'install':
      return (
        <>
          <Button variant="ghost" onClick={onClose}>
            {t('common:actions.close')}
          </Button>
          <Button variant="primary" iconEnd={<ArrowRight />} onClick={onNext}>
            {t('wizard.ranCommand')}
          </Button>
        </>
      )
    case 'waiting':
      return (
        <>
          <Button variant="ghost" icon={<Terminal />} onClick={onBack}>
            {t('wizard.showCommand')}
          </Button>
          <Button onClick={onClose}>{t('common:actions.close')}</Button>
        </>
      )
    case 'connected': {
      const assetId = state.enrolled?.assetId
      return (
        <>
          <Button variant="ghost" icon={<Plus />} onClick={onReset}>
            {t('wizard.addAnother')}
          </Button>
          {assetId ? (
            <Button asChild variant="primary">
              <Link to={`/assets/${assetId}`} onClick={onFinish}>
                {t('wizard.openAsset')}
                <ExternalLink aria-hidden />
              </Link>
            </Button>
          ) : (
            <Button variant="primary" onClick={onFinish}>
              {t('wizard.done')}
            </Button>
          )}
        </>
      )
    }
  }
}
