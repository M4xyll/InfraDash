import '@/i18n'

import { render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { TimeAgo } from './TimeAgo'

beforeEach(() => {
  vi.useFakeTimers({ now: new Date('2026-12-15T12:00:00Z') })
})

afterEach(() => {
  vi.useRealTimers()
})

describe('TimeAgo', () => {
  it('reads past dates relative to now', () => {
    render(<TimeAgo date="2026-12-15T11:57:00Z" />)
    expect(screen.getByText('3 minutes ago')).toBeInTheDocument()
  })

  it('reads future dates (expiries) as such', () => {
    render(<TimeAgo date="2026-12-16T12:00:00Z" />)
    expect(screen.getByText('in 1 day')).toBeInTheDocument()
  })

  it('absorbs small clock skew as "just now"', () => {
    render(<TimeAgo date="2026-12-15T12:00:10Z" />)
    expect(screen.getByText('just now')).toBeInTheDocument()
  })
})
