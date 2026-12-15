/** Application frame pieces. Features mostly need useTopbarCrumb and useRegisterCommands. */
export { AppShell } from './AppShell'
export { useRegisterCommands, type PaletteCommand } from './commandRegistry'
export { setCommandPaletteOpen } from './commandPaletteState'
export { useTopbarCrumb, useTopbarTrail } from './crumbStore'
export { NAV_GROUPS, type NavGroup, type NavItem } from './navigation'
export { StatusScreen, type StatusScreenProps } from './StatusScreen'
