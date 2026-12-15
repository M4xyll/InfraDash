import { useState } from 'react'

import type { TimeRange } from '@/api/types'
import { TimeRangePicker } from '@/components/data/TimeRangePicker'
import { AreaChart, BandwidthChart, LineChart } from '@/components/data/charts'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { formatPercent } from '@/lib/format'

import { demoBandwidth, demoCpu } from '../demoData'
import { Section } from '../Section'

/** Themed Recharts wrappers with crosshair tooltips. */
export function Charts() {
  const [range, setRange] = useState<TimeRange>('24h')
  return (
    <Section
      id="charts"
      title="Charts"
      description="Thin marks, one axis, recessive grid, a legend for two or more series, and a crosshair tooltip on every chart."
    >
      <Card>
        <CardHeader
          title="Bandwidth, all servers"
          description="Inbound and outbound against the 1 Gb/s commit"
          actions={<TimeRangePicker value={range} onChange={setRange} size="sm" />}
        />
        <CardBody>
          <BandwidthChart points={demoBandwidth} range={range} capacityMbps={1000} />
        </CardBody>
      </Card>
      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader title="CPU and memory" description="Last hour, per minute" />
          <CardBody>
            <LineChart
              data={demoCpu}
              series={[
                { key: 'cpu', label: 'CPU' },
                { key: 'memory', label: 'Memory' },
              ]}
              format={(v) => formatPercent(v)}
              range="1h"
              yDomain={[0, 100]}
              referenceLines={[{ y: 90, label: 'Alert at 90 %' }]}
              ariaLabel="CPU and memory usage over the last hour"
            />
          </CardBody>
        </Card>
        <Card>
          <CardHeader title="I/O wait" description="Single series: no legend" />
          <CardBody>
            <AreaChart
              data={demoCpu}
              series={[{ key: 'iowait', label: 'I/O wait' }]}
              format={(v) => formatPercent(v)}
              range="1h"
              ariaLabel="I/O wait over the last hour"
            />
          </CardBody>
        </Card>
      </div>
    </Section>
  )
}
