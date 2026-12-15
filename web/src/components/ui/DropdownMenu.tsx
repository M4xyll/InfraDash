import { Check, ChevronRight } from 'lucide-react'
import { DropdownMenu as Menu } from 'radix-ui'
import type { ComponentPropsWithRef, ReactNode } from 'react'

import { cn } from '@/lib/cn'

export const DropdownMenu = Menu.Root
export const DropdownMenuTrigger = Menu.Trigger
export const DropdownMenuGroup = Menu.Group
export const DropdownMenuSub = Menu.Sub
export const DropdownMenuRadioGroup = Menu.RadioGroup

const contentClasses =
  'z-popover min-w-44 overflow-hidden rounded-lg border border-line bg-surface-3 p-1 shadow-md ' +
  'origin-(--radix-dropdown-menu-content-transform-origin) data-[state=closed]:animate-pop-out data-[state=open]:animate-pop-in'

const itemClasses =
  'relative flex h-8 cursor-default items-center gap-2 rounded-sm px-2 text-sm text-fg outline-none select-none ' +
  'data-disabled:pointer-events-none data-disabled:opacity-50 data-highlighted:bg-surface-2 ' +
  '[&_svg]:size-4 [&_svg]:shrink-0 [&_svg]:text-fg-subtle'

export function DropdownMenuContent({
  className,
  sideOffset = 6,
  align = 'end',
  ...props
}: ComponentPropsWithRef<typeof Menu.Content>) {
  return (
    <Menu.Portal>
      <Menu.Content
        sideOffset={sideOffset}
        align={align}
        collisionPadding={8}
        className={cn(contentClasses, className)}
        {...props}
      />
    </Menu.Portal>
  )
}

export interface DropdownMenuItemProps extends ComponentPropsWithRef<typeof Menu.Item> {
  icon?: ReactNode
  shortcut?: ReactNode
  tone?: 'default' | 'danger'
}

export function DropdownMenuItem({
  icon,
  shortcut,
  tone = 'default',
  className,
  children,
  ...props
}: DropdownMenuItemProps) {
  return (
    <Menu.Item
      className={cn(
        itemClasses,
        tone === 'danger' && 'text-down data-highlighted:bg-down-soft [&_svg]:text-down',
        className,
      )}
      {...props}
    >
      {icon}
      <span className="flex-1 truncate">{children}</span>
      {shortcut ? <span className="ml-4 text-xs text-fg-faint">{shortcut}</span> : null}
    </Menu.Item>
  )
}

export function DropdownMenuCheckboxItem({
  className,
  children,
  ...props
}: ComponentPropsWithRef<typeof Menu.CheckboxItem>) {
  return (
    <Menu.CheckboxItem className={cn(itemClasses, 'pl-7', className)} {...props}>
      <Menu.ItemIndicator className="absolute left-2 flex">
        <Check className="text-accent-ink!" aria-hidden />
      </Menu.ItemIndicator>
      {children}
    </Menu.CheckboxItem>
  )
}

export function DropdownMenuRadioItem({
  className,
  children,
  ...props
}: ComponentPropsWithRef<typeof Menu.RadioItem>) {
  return (
    <Menu.RadioItem className={cn(itemClasses, 'pl-7', className)} {...props}>
      <Menu.ItemIndicator className="absolute left-2 flex">
        <Check className="text-accent-ink!" aria-hidden />
      </Menu.ItemIndicator>
      {children}
    </Menu.RadioItem>
  )
}

export function DropdownMenuLabel({
  className,
  ...props
}: ComponentPropsWithRef<typeof Menu.Label>) {
  return (
    <Menu.Label className={cn('px-2 pt-1.5 pb-1 text-xs text-fg-subtle', className)} {...props} />
  )
}

export function DropdownMenuSeparator({
  className,
  ...props
}: ComponentPropsWithRef<typeof Menu.Separator>) {
  return <Menu.Separator className={cn('-mx-1 my-1 h-px bg-line-subtle', className)} {...props} />
}

export function DropdownMenuSubTrigger({
  className,
  children,
  icon,
  ...props
}: ComponentPropsWithRef<typeof Menu.SubTrigger> & { icon?: ReactNode }) {
  return (
    <Menu.SubTrigger
      className={cn(itemClasses, 'data-[state=open]:bg-surface-2', className)}
      {...props}
    >
      {icon}
      <span className="flex-1">{children}</span>
      <ChevronRight aria-hidden />
    </Menu.SubTrigger>
  )
}

export function DropdownMenuSubContent({
  className,
  ...props
}: ComponentPropsWithRef<typeof Menu.SubContent>) {
  return (
    <Menu.Portal>
      <Menu.SubContent sideOffset={6} className={cn(contentClasses, className)} {...props} />
    </Menu.Portal>
  )
}
