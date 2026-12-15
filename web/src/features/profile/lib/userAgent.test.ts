import { describe, expect, it } from 'vitest'

import { deviceLabel, parseUserAgent } from './userAgent'

const UA = {
  firefoxLinux: 'Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0',
  chromeWindows:
    'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
  edgeWindows:
    'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.2903.86',
  safariMac:
    'Mozilla/5.0 (Macintosh; Intel Mac OS X 14_7_1) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15',
  safariIphone:
    'Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1',
  chromeIpad:
    'Mozilla/5.0 (iPad; CPU OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0.6778.73 Mobile/15E148 Safari/604.1',
  chromeAndroidPhone:
    'Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36',
  samsungTablet:
    'Mozilla/5.0 (Linux; Android 13; SM-X710) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Safari/537.36',
  operaMac:
    'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 OPR/115.0.0.0',
  curl: 'curl/8.11.0',
  go: 'Go-http-client/1.1',
}

describe('parseUserAgent', () => {
  it.each([
    ['firefoxLinux', 'Firefox', 'Linux', 'desktop'],
    ['chromeWindows', 'Chrome', 'Windows', 'desktop'],
    ['edgeWindows', 'Edge', 'Windows', 'desktop'],
    ['safariMac', 'Safari', 'macOS', 'desktop'],
    ['safariIphone', 'Safari', 'iOS', 'mobile'],
    ['chromeIpad', 'Chrome', 'iPadOS', 'tablet'],
    ['chromeAndroidPhone', 'Chrome', 'Android', 'mobile'],
    ['samsungTablet', 'Samsung Internet', 'Android', 'tablet'],
    ['operaMac', 'Opera', 'macOS', 'desktop'],
  ] as const)('recognises %s', (name, browser, os, kind) => {
    expect(parseUserAgent(UA[name])).toEqual({ browser, os, kind })
  })

  it('recognises command-line clients', () => {
    expect(parseUserAgent(UA.curl)).toEqual({ browser: 'curl', os: null, kind: 'cli' })
    expect(parseUserAgent(UA.go).kind).toBe('cli')
  })

  it('handles empty and unknown agents', () => {
    expect(parseUserAgent('')).toEqual({ browser: null, os: null, kind: 'unknown' })
    expect(parseUserAgent(null).kind).toBe('unknown')
    expect(parseUserAgent('SomethingElse/1.0')).toEqual({
      browser: null,
      os: null,
      kind: 'unknown',
    })
  })
})

describe('deviceLabel', () => {
  it('builds the label parts', () => {
    expect(deviceLabel(parseUserAgent(UA.firefoxLinux))).toEqual({
      key: 'sessions.device.browserOnOs',
      values: { browser: 'Firefox', os: 'Linux' },
    })
    expect(deviceLabel(parseUserAgent(UA.curl))).toEqual({
      key: 'sessions.device.only',
      values: { name: 'curl' },
    })
    expect(deviceLabel(parseUserAgent(''))).toEqual({ key: 'sessions.device.unknown', values: {} })
  })
})
