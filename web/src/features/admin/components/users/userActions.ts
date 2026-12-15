import type { User } from '@/api/types'

/** Dialogs opened from a user row. */
export type UserAction = 'edit' | 'resetPassword' | 'resetTwoFactor' | 'toggleActive' | 'delete'

/** The dialog currently open on the users page. */
export interface UserDialogState {
  action: UserAction
  user: User
}
