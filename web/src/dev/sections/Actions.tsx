import { Download, Plus, RefreshCw, Trash2 } from 'lucide-react'

import { StatusBadge } from '@/components/data/StatusBadge'
import { StatusDot } from '@/components/data/StatusDot'
import { Avatar } from '@/components/ui/Avatar'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { IconButton } from '@/components/ui/IconButton'
import { Kbd } from '@/components/ui/Kbd'
import { Tooltip } from '@/components/ui/Tooltip'
import { ASSET_STATUSES } from '@/lib/status'

import { Section, Specimen } from '../Section'

/** Buttons, badges, status marks. */
export function Actions() {
  return (
    <Section
      id="actions"
      title="Actions and status"
      description="One primary button per view. Status is encoded by colour, shape and text."
    >
      <Specimen title="Button variants">
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="primary" icon={<Plus />}>
            Add server
          </Button>
          <Button icon={<RefreshCw />}>Refresh</Button>
          <Button variant="outline" icon={<Download />}>
            Export
          </Button>
          <Button variant="ghost">Cancel</Button>
          <Button variant="danger" icon={<Trash2 />}>
            Delete server
          </Button>
          <Button variant="primary" loading>
            Saving
          </Button>
          <Button disabled>Disabled</Button>
        </div>
      </Specimen>
      <Specimen title="Sizes and icon buttons">
        <div className="flex flex-wrap items-center gap-2">
          <Button size="xs">Extra small</Button>
          <Button size="sm">Small</Button>
          <Button size="md">Medium</Button>
          <Button size="lg">Large</Button>
          <IconButton label="Refresh" icon={<RefreshCw />} />
          <IconButton label="Delete" icon={<Trash2 />} variant="ghost" />
          <Tooltip content="Tooltips open after a short delay">
            <Button variant="ghost">Hover me</Button>
          </Tooltip>
          <span className="flex items-center gap-1 text-sm text-fg-subtle">
            <Kbd>Ctrl</Kbd>
            <Kbd>K</Kbd>
          </span>
        </div>
      </Specimen>
      <Specimen title="Status badges and dots (asset statuses)">
        <div className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center gap-2">
            {ASSET_STATUSES.map((s) => (
              <StatusBadge key={s} status={s} />
            ))}
          </div>
          <div className="flex flex-wrap items-center gap-4">
            {ASSET_STATUSES.map((s) => (
              <span key={s} className="flex items-center gap-2 text-sm text-fg-muted">
                <StatusDot status={s} size="lg" /> {s}
              </span>
            ))}
          </div>
        </div>
      </Specimen>
      <Specimen title="Badges and avatars">
        <div className="flex flex-wrap items-center gap-2">
          <Badge>Default</Badge>
          <Badge tone="up" dot>
            Synced
          </Badge>
          <Badge tone="degraded" variant="outline">
            Overcommitted
          </Badge>
          <Badge tone="down" variant="solid">
            Attack ongoing
          </Badge>
          <Badge mono>v1.4.2</Badge>
          <span className="mx-2 h-5 w-px bg-line" />
          <Avatar name="Alice Martin" size="sm" />
          <Avatar name="Bob" size="md" />
          <Avatar name="Chloé Dupont" size="lg" />
        </div>
      </Specimen>
    </Section>
  )
}
