import { useFormState } from 'react-hook-form'

import { Button, type ButtonProps } from '@/components/ui/Button'

/** Submit button of the enclosing <Form>: shows a spinner while submitting. */
export function SubmitButton({ variant = 'primary', loading, ...props }: ButtonProps) {
  const { isSubmitting } = useFormState()
  return <Button type="submit" variant={variant} loading={loading ?? isSubmitting} {...props} />
}
