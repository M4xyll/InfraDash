import '@/i18n'

import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'

import { ConfirmDialog } from './ConfirmDialog'
import { Dialog, DialogContent } from './Dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from './DropdownMenu'
import { Sheet, SheetContent } from './Sheet'
import { returnFocusTarget } from './returnFocus'

/** A dialog opened in controlled mode from a plain button (no DialogTrigger). */
function ButtonOpened({ onCloseAutoFocus }: { onCloseAutoFocus?: (event: Event) => void }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        Open
      </button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent title="Edit" onCloseAutoFocus={onCloseAutoFocus}>
          <input aria-label="Name" />
        </DialogContent>
      </Dialog>
    </>
  )
}

/** A sheet opened from a dropdown menu item, the usual row-action pattern. */
function MenuOpened() {
  const [open, setOpen] = useState(false)
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger>Actions</DropdownMenuTrigger>
        <DropdownMenuContent>
          <DropdownMenuItem onSelect={() => setOpen(true)}>Edit</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent title="Edit">
          <input aria-label="Name" />
        </SheetContent>
      </Sheet>
    </>
  )
}

function ConfirmOpened() {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        Delete
      </button>
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        title="Delete server?"
        confirmLabel="Delete server"
        onConfirm={() => undefined}
      />
    </>
  )
}

describe('focus return on close', () => {
  it('returns focus to the button that opened a controlled dialog', async () => {
    const user = userEvent.setup()
    render(<ButtonOpened />)
    const opener = screen.getByRole('button', { name: 'Open' })
    await user.click(opener)
    const dialog = await screen.findByRole('dialog')
    await waitFor(() => expect(dialog).toContainElement(document.activeElement as HTMLElement))

    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await waitFor(() => expect(opener).toHaveFocus())
  })

  it('returns focus to the menu trigger when opened from a menu item', async () => {
    const user = userEvent.setup()
    render(<MenuOpened />)
    const trigger = screen.getByRole('button', { name: 'Actions' })
    trigger.focus()
    await user.keyboard('{Enter}')
    const item = await screen.findByRole('menuitem', { name: 'Edit' })
    await waitFor(() => expect(item).toHaveFocus())
    await user.keyboard('{Enter}')
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument())

    await user.click(screen.getByRole('button', { name: 'Close' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await waitFor(() => expect(trigger).toHaveFocus())
  })

  it('works for ConfirmDialog', async () => {
    const user = userEvent.setup()
    render(<ConfirmOpened />)
    const opener = screen.getByRole('button', { name: 'Delete' })
    await user.click(opener)
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
    await waitFor(() => expect(opener).toHaveFocus())
  })

  it('lets a consumer handler that prevents the default keep control', async () => {
    const user = userEvent.setup()
    let calls = 0
    render(
      <ButtonOpened
        onCloseAutoFocus={(event) => {
          calls++
          event.preventDefault()
        }}
      />,
    )
    const opener = screen.getByRole('button', { name: 'Open' })
    await user.click(opener)
    expect(await screen.findByRole('dialog')).toBeInTheDocument()

    await user.keyboard('{Escape}')
    await waitFor(() => expect(calls).toBe(1))
    expect(opener).not.toHaveFocus()
  })
})

describe('returnFocusTarget', () => {
  it('resolves menu items to the menu trigger, through submenus', () => {
    document.body.innerHTML = `
      <button id="trigger">Actions</button>
      <div role="menu" aria-labelledby="trigger">
        <div role="menuitem" id="sub-trigger">More</div>
      </div>
      <div role="menu" aria-labelledby="sub-trigger">
        <div role="menuitem" id="item">Edit</div>
      </div>
      <button aria-controls="other-menu">Other</button>
      <div role="menu" id="other-menu"><div role="menuitem" id="other-item">Go</div></div>
      <div role="menu"><div role="menuitem" id="orphan">Lost</div></div>`
    const byId = (id: string) => document.getElementById(id)
    expect(returnFocusTarget(byId('item'))).toBe(byId('trigger'))
    expect(returnFocusTarget(byId('other-item'))?.textContent).toBe('Other')
    expect(returnFocusTarget(byId('orphan'))).toBeNull()
    expect(returnFocusTarget(byId('trigger'))).toBe(byId('trigger'))
    expect(returnFocusTarget(document.body)).toBeNull()
    expect(returnFocusTarget(null)).toBeNull()
    document.body.innerHTML = ''
  })
})
