import { useCallback, useState } from 'react'

import { useTwoFactorSetup } from '../../api'

/**
 * Open state of the 2FA enrolment dialog plus its pending secret. The
 * secret is requested by the click that opens the dialog (not by an effect,
 * which could run twice and leave the server with a different secret).
 */
export function useTwoFactorSetupFlow() {
  const setup = useTwoFactorSetup()
  const [open, setOpen] = useState(false)
  const { mutate, reset } = setup
  const start = useCallback(() => {
    reset()
    mutate()
    setOpen(true)
  }, [mutate, reset])
  return { open, setOpen, start, setup }
}

export type TwoFactorSetupFlow = ReturnType<typeof useTwoFactorSetupFlow>
