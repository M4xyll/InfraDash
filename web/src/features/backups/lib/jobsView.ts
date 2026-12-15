/** URL-backed filters of the jobs table; `target_id` is also set by a target card's "N jobs" link. */
export const JOB_FILTERS = ['target_id', 'status'] as const

/** Anchor of the jobs section (a target card scrolls to it after filtering). */
export const JOBS_SECTION_ID = 'backup-jobs'
