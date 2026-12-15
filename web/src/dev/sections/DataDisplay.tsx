import { Activity, AlertTriangle, HardDrive, Server, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { AssetStatus, TimeRange } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { ActiveFilters, FilterChips } from '@/components/data/FilterChips'
import { Gauge } from '@/components/data/Gauge'
import { IPAddress } from '@/components/data/IPAddress'
import { KeyValueGrid } from '@/components/data/KeyValueGrid'
import { SearchInput } from '@/components/data/SearchInput'
import { Sparkline } from '@/components/data/Sparkline'
import { StatTile } from '@/components/data/StatTile'
import { StatusBadge } from '@/components/data/StatusBadge'
import { StatusDot } from '@/components/data/StatusDot'
import { TagList } from '@/components/data/TagList'
import { TimeAgo } from '@/components/data/TimeAgo'
import { TimeRangePicker } from '@/components/data/TimeRangePicker'
import { Bitrate, Bytes, Percent } from '@/components/data/Units'
import { UsageBar } from '@/components/data/UsageBar'
import { Button } from '@/components/ui/Button'
import { Toolbar, ToolbarGroup, ToolbarSpacer } from '@/components/ui/Toolbar'
import { ASSET_STATUSES } from '@/lib/status'

import { demoServers, demoSparkline, type DemoServer } from '../demoData'
import { Section, Specimen } from '../Section'

/** Fixed at module load so renders stay pure. */
const FOUR_MINUTES_AGO = Date.now() - 4 * 60_000

const columns: DataTableColumn<DemoServer>[] = [
  {
    id: 'name',
    header: 'Name',
    cell: (s) => <AssetLink asset={{ id: s.id, kind: 'server', name: s.name, status: s.status }} />,
    sortValue: (s) => s.name,
  },
  {
    id: 'status',
    header: 'Status',
    cell: (s) => <StatusBadge status={s.status} />,
    sortValue: (s) => s.status,
  },
  { id: 'ip', header: 'Primary IP', cell: (s) => <IPAddress value={s.ip} />, hideBelow: 'md' },
  {
    id: 'location',
    header: 'Location',
    cell: (s) => s.location,
    sortValue: (s) => s.location,
    hideBelow: 'lg',
  },
  {
    id: 'cpu',
    header: 'CPU',
    align: 'right',
    cell: (s) => <Percent value={s.status === 'down' ? null : s.cpu} />,
    sortValue: (s) => (s.status === 'down' ? null : s.cpu),
  },
  {
    id: 'memory',
    header: 'Memory',
    width: '12rem',
    cell: (s) => (
      <UsageBar used={s.memoryUsed} total={s.memoryTotal} size="sm" showLegend={false} />
    ),
    hideBelow: 'md',
  },
  { id: 'tags', header: 'Tags', cell: (s) => <TagList tags={s.tags} max={2} />, hideBelow: 'xl' },
  {
    id: 'seen',
    header: 'Last seen',
    align: 'right',
    cell: (s) => <TimeAgo date={s.lastSeen} />,
    sortValue: (s) => s.lastSeen,
  },
]

/** Metrics, tables, filters. */
export function DataDisplay() {
  const { t } = useTranslation()
  const [range, setRange] = useState<TimeRange>('24h')
  const [status, setStatus] = useState<AssetStatus | null>(null)
  const [query, setQuery] = useState('')
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const [offset, setOffset] = useState(0)
  const rows = useMemo(
    () =>
      demoServers.filter(
        (s) => (!status || s.status === status) && (!query || s.name.includes(query.toLowerCase())),
      ),
    [status, query],
  )
  const counts = useMemo(() => {
    const map = new Map<string, number>()
    demoServers.forEach((s) => map.set(s.status, (map.get(s.status) ?? 0) + 1))
    return map
  }, [])

  return (
    <Section
      id="data"
      title="Data display"
      description="Tabular figures, units that format themselves, and status that never relies on colour alone."
    >
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatTile
          label="Assets up"
          value="142"
          hint="of 148 monitored"
          tone="up"
          icon={<Server />}
          to="/servers"
        />
        <StatTile label="Down" value="2" hint="since 14:02" tone="down" icon={<AlertTriangle />} />
        <StatTile
          label="Total bandwidth"
          value={<Bitrate bps={7.42e9} />}
          hint="of 20 Gb/s"
          icon={<Activity />}
          delta={{ value: 12.4, upIsGood: false, label: 'vs yesterday' }}
          sparkline={<Sparkline data={demoSparkline} color="var(--c-chart-1)" height={28} />}
        />
        <StatTile
          label="Storage allocated"
          value={<Bytes value={312e12} />}
          hint="of 480 TB"
          icon={<HardDrive />}
          loading={false}
        />
      </div>
      <div className="grid gap-6 lg:grid-cols-3">
        <Specimen
          title="Usage bars (used, allocated, overcommit)"
          className="flex flex-col gap-5 lg:col-span-2"
        >
          <UsageBar label="ssd-pool" used={1.2e12} total={3.84e12} allocated={2.9e12} />
          <UsageBar label="hdd-archive" used={14.1e12} total={16e12} />
          <UsageBar
            label="nvme-fast (overcommitted)"
            used={0.9e12}
            total={1.92e12}
            allocated={2.6e12}
          />
        </Specimen>
        <Specimen title="Gauges" className="flex items-center justify-around">
          <Gauge value={34} label="CPU" />
          <Gauge value={83} label="Memory" />
          <Gauge value={97} label="Disk" />
        </Specimen>
      </div>
      <div className="grid gap-6 lg:grid-cols-2">
        <Specimen title="Key-value grid">
          <KeyValueGrid
            items={[
              { label: 'Hostname', value: 'pve-par-01.infra.example' },
              { label: 'Primary IP', value: <IPAddress value="203.0.113.10" /> },
              { label: 'Agent', value: 'v1.4.2', mono: true },
              { label: 'Uptime', value: '41 days' },
              {
                label: 'Machine ID',
                value: '4c4c4544-0048-3510-8052-b4c04f4e3732',
                mono: true,
                copy: '4c4c4544-0048-3510-8052-b4c04f4e3732',
                wide: true,
              },
            ]}
          />
        </Specimen>
        <Specimen title="Inline values">
          <div className="flex flex-col gap-3 text-sm text-fg-muted">
            <p className="flex items-center gap-2">
              <StatusDot status="down" /> Monitor down <TimeAgo date={FOUR_MINUTES_AGO} />
            </p>
            <p>
              Disk <Bytes value={1_099_511_627_776} />, link <Bitrate bps={940_000_000} />, load{' '}
              <Percent value={42.5} />
            </p>
            <p className="flex flex-wrap items-center gap-2">
              <IPAddress value="2001:db8:4f2a::1" /> <IPAddress value="198.51.100.0/24" />
            </p>
            <TagList tags={['proxmox', 'prod', 'critical', 'paris', 'nvme']} max={3} />
          </div>
        </Specimen>
      </div>
      <Specimen title="Filters, search, time range and table" className="flex flex-col gap-4 p-0">
        <Toolbar className="px-4 pt-4">
          <ToolbarGroup>
            <SearchInput
              value={query}
              onChange={setQuery}
              placeholder="Search servers"
              aria-label="Search servers"
            />
            <FilterChips
              label="Status"
              value={status}
              onChange={setStatus}
              options={ASSET_STATUSES.map((s) => ({
                value: s,
                label: t(`common:status.asset.${s}`),
                count: counts.get(s) ?? 0,
                icon: <StatusDot status={s} size="sm" />,
              }))}
            />
          </ToolbarGroup>
          <ToolbarSpacer />
          <TimeRangePicker value={range} onChange={setRange} />
        </Toolbar>
        <ActiveFilters
          className="px-4"
          filters={
            status
              ? [{ key: 'status', label: `Status: ${status}`, onRemove: () => setStatus(null) }]
              : []
          }
          onClearAll={() => setStatus(null)}
        />
        {selected.size > 0 ? (
          <div className="mx-4 flex items-center gap-3 rounded-lg border border-accent-line bg-accent-soft px-3 py-2 text-sm text-fg">
            {selected.size} selected
            <Button size="sm" variant="ghost" icon={<Trash2 />}>
              Delete
            </Button>
          </div>
        ) : null}
        <DataTable
          caption="Servers"
          columns={columns}
          rows={rows}
          getRowId={(s) => s.id}
          clientSort
          defaultClientSort="name"
          selection={{ selected, onChange: setSelected }}
          pagination={{ total: 148, limit: 50, offset, onOffsetChange: setOffset }}
          className="rounded-none border-x-0 border-b-0"
        />
      </Specimen>
    </Section>
  )
}
