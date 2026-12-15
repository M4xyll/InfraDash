/** Kinds of tokens in pretty-printed JSON, for the metadata viewer's colours. */
export type JsonTokenKind = 'key' | 'string' | 'number' | 'boolean' | 'null' | 'punct'

export interface JsonToken {
  kind: JsonTokenKind
  text: string
}

const TOKEN_RE =
  /("(?:\\.|[^"\\])*")(\s*:)?|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)|\b(true|false)\b|\b(null)\b|([^"\d\-tfn]+|.)/gy

/**
 * Splits `JSON.stringify(value, null, 2)` into coloured tokens. Rendering
 * spans (instead of injecting HTML) keeps metadata from ever becoming markup.
 */
export function tokenizeJson(json: string): JsonToken[] {
  const tokens: JsonToken[] = []
  const push = (kind: JsonTokenKind, text: string) => {
    const last = tokens[tokens.length - 1]
    if (kind === 'punct' && last?.kind === 'punct') last.text += text
    else tokens.push({ kind, text })
  }
  TOKEN_RE.lastIndex = 0
  let match: RegExpExecArray | null
  while ((match = TOKEN_RE.exec(json)) !== null) {
    const [, str, colon, num, bool, nul, other] = match
    if (str !== undefined) {
      push(colon ? 'key' : 'string', str)
      if (colon) push('punct', colon)
    } else if (num !== undefined) push('number', num)
    else if (bool !== undefined) push('boolean', bool)
    else if (nul !== undefined) push('null', nul)
    else if (other !== undefined) push('punct', other)
  }
  return tokens
}

/** Pretty JSON of audit metadata; `{}` for empty objects. */
export function prettyJson(value: unknown): string {
  try {
    return JSON.stringify(value ?? {}, null, 2) ?? '{}'
  } catch {
    return '{}'
  }
}
