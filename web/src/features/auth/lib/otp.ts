/** The digits typed so far in an OtpInput value (empty slots removed). */
export function otpDigits(value: string): string {
  return value.replace(/\D/g, '')
}
