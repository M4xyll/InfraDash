import { useTranslation } from 'react-i18next'

import type { AssetStatus, TopoNodeType } from '@/api/types'

/**
 * Screen-reader summary of a node ("Server, down"): the visual status is
 * carried by colour and shape, this says it in words.
 */
export function NodeA11yLabel({
  type,
  status,
}: {
  type: TopoNodeType
  status: AssetStatus | null
}) {
  const { t } = useTranslation('topology')
  const kind = t(`nodeType.${type}`)
  return (
    <span className="sr-only">
      {status ? t('node.a11y', { kind, status: t(`common:status.asset.${status}`) }) : kind}
    </span>
  )
}
