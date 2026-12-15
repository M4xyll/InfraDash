import type { ReactNode } from 'react'

import { Card, CardBody, CardHeader } from '@/components/ui/Card'

/** Card framing one chart: title, optional subtitle and header actions. */
export function ChartCard({
  title,
  description,
  actions,
  className,
  children,
}: {
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  className?: string
  children: ReactNode
}) {
  return (
    <Card className={className}>
      <CardHeader title={title} description={description} actions={actions} />
      <CardBody>{children}</CardBody>
    </Card>
  )
}
