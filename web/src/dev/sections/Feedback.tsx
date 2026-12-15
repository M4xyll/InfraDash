import { Inbox, Server, Trash2 } from 'lucide-react'
import { useState } from 'react'

import { ApiError } from '@/api/errors'
import { Button } from '@/components/ui/Button'
import { CodeBlock } from '@/components/ui/CodeBlock'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { Dialog, DialogContent, DialogTrigger } from '@/components/ui/Dialog'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { Progress } from '@/components/ui/Progress'
import { SecretReveal } from '@/components/ui/SecretReveal'
import { Sheet, SheetContent, SheetTrigger } from '@/components/ui/Sheet'
import { Skeleton, SkeletonText } from '@/components/ui/Skeleton'
import { Spinner } from '@/components/ui/Spinner'
import { notify } from '@/components/ui/toast'

import { Section, Specimen } from '../Section'

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

/** Toasts, overlays, loading, empty and error states. */
export function Feedback() {
  const [confirmOpen, setConfirmOpen] = useState(false)
  return (
    <Section
      id="feedback"
      title="Feedback and overlays"
      description="Every async state has a designed look: loading, empty, failed, done."
    >
      <Specimen title="Toasts">
        <div className="flex flex-wrap gap-2">
          <Button onClick={() => notify.success('Server created', 'pve-par-03 is now monitored.')}>
            Success
          </Button>
          <Button
            onClick={() => notify.info('Sync started', 'Proxmox inventory refresh in progress.')}
          >
            Info
          </Button>
          <Button onClick={() => notify.warning('Pool almost full', 'ssd-pool is at 91 %.')}>
            Warning
          </Button>
          <Button
            onClick={() =>
              notify.error(new ApiError(409, 'conflict', 'A subnet with this CIDR already exists'))
            }
          >
            API error
          </Button>
          <Button
            onClick={() =>
              void notify.promise(wait(1500), {
                loading: 'Running check…',
                success: 'Check passed in 12 ms',
              })
            }
          >
            Promise
          </Button>
        </div>
      </Specimen>
      <div className="grid gap-6 lg:grid-cols-2">
        <Specimen title="Dialogs and sheets">
          <div className="flex flex-wrap gap-2">
            <Dialog>
              <DialogTrigger asChild>
                <Button>Open dialog</Button>
              </DialogTrigger>
              <DialogContent
                title="Rename server"
                description="The name is shown everywhere in InfraDash."
                icon={<Server />}
              >
                <p className="text-sm text-fg-muted">
                  Dialog body. Focus is trapped and restored on close.
                </p>
              </DialogContent>
            </Dialog>
            <Sheet>
              <SheetTrigger asChild>
                <Button>Open sheet</Button>
              </SheetTrigger>
              <SheetContent title="Edit monitor" description="Side panel for longer forms.">
                <SkeletonText lines={6} />
              </SheetContent>
            </Sheet>
            <Button variant="danger" icon={<Trash2 />} onClick={() => setConfirmOpen(true)}>
              Delete server
            </Button>
            <ConfirmDialog
              open={confirmOpen}
              onOpenChange={setConfirmOpen}
              title="Delete pve-par-01?"
              description="Its VMs, containers, IP assignments and history are removed. This cannot be undone."
              confirmLabel="Delete server"
              tone="danger"
              confirmationText="pve-par-01"
              onConfirm={() => wait(800)}
            />
          </div>
        </Specimen>
        <Specimen title="Loading">
          <div className="flex flex-col gap-4">
            <div className="flex items-center gap-4">
              <Spinner />
              <Progress value={64} aria-label="Upload" className="flex-1" />
              <Progress value={null} aria-label="Syncing" className="flex-1" />
            </div>
            <div className="flex items-center gap-3">
              <Skeleton className="size-9 rounded-md" />
              <SkeletonText lines={2} className="flex-1" />
            </div>
          </div>
        </Specimen>
      </div>
      <div className="grid gap-6 lg:grid-cols-2">
        <Specimen title="Empty state" className="p-0">
          <EmptyState
            icon={<Inbox />}
            title="No servers yet"
            description="Add your first server by hand, or install the agent to register it automatically."
            action={<Button variant="primary">Add server</Button>}
            secondaryAction={<Button variant="ghost">Install the agent</Button>}
          />
        </Specimen>
        <Specimen title="Error state" className="p-0">
          <ErrorState
            error={new ApiError(0, 'network_error', 'Failed to fetch')}
            onRetry={() => undefined}
          />
        </Specimen>
      </div>
      <div className="grid gap-6 lg:grid-cols-2">
        <Specimen title="Secret shown once">
          <SecretReveal secret="idt_EXAMPLEexampleEXAMPLEexampleEXAMPLE01234" />
        </Specimen>
        <Specimen title="Code block">
          <CodeBlock
            prompt
            caption="Install the agent"
            code={
              '(echo INFRADASH_ENROLL_TOKEN=ide_…; curl -fsSL https://infradash.example.com/install.sh) | sudo bash -s'
            }
          />
        </Specimen>
      </div>
    </Section>
  )
}
