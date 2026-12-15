import '@/i18n'

import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { TooltipProvider } from '@/components/ui/Tooltip'

import { TagList } from './TagList'

describe('TagList', () => {
  it('names the overflow chip with its visible count and the hidden tags', () => {
    render(
      <TooltipProvider>
        <TagList tags={['prod', 'edge', 'eu', 'nvme', '10g']} max={3} />
      </TooltipProvider>,
    )
    const more = screen.getByRole('button', { name: '+2 more: nvme, 10g' })
    expect(more).toHaveTextContent('+2')
  })

  it('has no overflow chip when every tag fits', () => {
    render(<TagList tags={['prod']} />)
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })
})
