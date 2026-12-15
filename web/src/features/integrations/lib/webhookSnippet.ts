/** Example event sent by the snippet (documentation range IP: 203.0.113.0/24). */
export const SAMPLE_WEBHOOK_BODY = JSON.stringify({
  events: [{ id: 'evt-1001', ip: '203.0.113.10', status: 'active', vector: 'UDP flood' }],
})

/** Single-quotes a value for POSIX shells ('it'\''s'). */
export function shellQuote(value: string): string {
  return `'${value.replaceAll("'", `'\\''`)}'`
}

export interface WebhookSnippetOptions {
  /** Inbound URL of the integration (`webhook_url`). */
  url: string
  /** Shown instead of the real secret, which the UI never knows. */
  secretPlaceholder?: string
  body?: string
}

/**
 * curl + openssl example of a signed delivery (docs/api.md §8): the
 * signature is HMAC-SHA256(signing_secret, timestamp + "." + body), sent as
 * `X-InfraDash-Signature: sha256=<hex>` with `X-InfraDash-Timestamp`.
 * `awk '{print $NF}'` keeps the hex digest whatever the OpenSSL version
 * prints before it ("(stdin)= " or "SHA2-256(stdin)= ").
 */
export function buildWebhookSnippet({
  url,
  secretPlaceholder = 'your-signing-secret',
  body = SAMPLE_WEBHOOK_BODY,
}: WebhookSnippetOptions): string {
  return [
    `SECRET=${shellQuote(secretPlaceholder)}`,
    `URL=${shellQuote(url)}`,
    `BODY=${shellQuote(body)}`,
    'TS=$(date +%s)',
    `SIG=$(printf '%s.%s' "$TS" "$BODY" | openssl dgst -sha256 -hmac "$SECRET" | awk '{print $NF}')`,
    'curl -fsS -X POST "$URL" \\',
    "  -H 'Content-Type: application/json' \\",
    '  -H "X-InfraDash-Timestamp: $TS" \\',
    '  -H "X-InfraDash-Signature: sha256=$SIG" \\',
    '  --data "$BODY"',
  ].join('\n')
}
