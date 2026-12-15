import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'

import { otpDigits } from '../lib/otp'
import { OtpInput } from './OtpInput'

function Harness({ onComplete }: { onComplete: (code: string) => void }) {
  const [value, setValue] = useState('')
  return (
    <>
      <OtpInput value={value} onChange={setValue} onComplete={onComplete} />
      <output data-testid="value">{otpDigits(value)}</output>
    </>
  )
}

describe('OtpInput', () => {
  it('auto-advances while typing and completes', async () => {
    const user = userEvent.setup()
    const onComplete = vi.fn()
    render(<Harness onComplete={onComplete} />)
    const boxes = screen.getAllByRole('textbox')
    expect(boxes).toHaveLength(6)
    await user.click(boxes[0]!)
    await user.keyboard('123456')
    expect(screen.getByTestId('value')).toHaveTextContent('123456')
    expect(onComplete).toHaveBeenCalledWith('123456')
  })

  it('fills every box on paste, ignoring non-digits', async () => {
    const user = userEvent.setup()
    const onComplete = vi.fn()
    render(<Harness onComplete={onComplete} />)
    await user.click(screen.getAllByRole('textbox')[0]!)
    await user.paste('987 654')
    expect(screen.getByTestId('value')).toHaveTextContent('987654')
    expect(onComplete).toHaveBeenCalledWith('987654')
  })

  it('goes back on backspace in an empty box', async () => {
    const user = userEvent.setup()
    render(<Harness onComplete={vi.fn()} />)
    const boxes = screen.getAllByRole('textbox')
    await user.click(boxes[0]!)
    await user.keyboard('12')
    expect(boxes[2]).toHaveFocus()
    await user.keyboard('{Backspace}')
    expect(boxes[1]).toHaveFocus()
    expect(screen.getByTestId('value')).toHaveTextContent(/^1$/)
  })
})
