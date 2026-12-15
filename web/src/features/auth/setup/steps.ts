/** Steps of the setup wizard, in order (i18n keys under auth:setup.*). */
export const SETUP_STEPS = ['token', 'account', 'instance'] as const

export type SetupStepKey = (typeof SETUP_STEPS)[number]
