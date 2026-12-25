// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import {
  browserLabel,
  fingerprint,
  isAppleMobile,
  keyBytes,
  pushState,
  subscriptionBody,
} from '../app/utils/push'

const firefox = 'Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0'
const iphone =
  'Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1'
const mac =
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Safari/605.1.15'
const edge =
  'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36 Edg/140.0'
const android =
  'Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Mobile Safari/537.36'

describe('keyBytes', () => {
  it('reads the Base64 URL form without padding', () => {
    expect([...keyBytes('-_8')]).toEqual([251, 255])
  })
})

describe('subscriptionBody', () => {
  const keys = { p256dh: 'p', auth: 'a' }
  it('takes what the server needs', () => {
    expect(subscriptionBody({ endpoint: 'https://push.example.com/1', keys }, 'Firefox, Linux')).toEqual({
      endpoint: 'https://push.example.com/1',
      p256dh: 'p',
      auth: 'a',
      label: 'Firefox, Linux',
    })
  })

  it.each([{ keys }, { endpoint: 'e' }, { endpoint: 'e', keys: { auth: 'a' } }])(
    'returns nothing when a part is missing: %o',
    (subscription) => {
      expect(subscriptionBody(subscription, 'x')).toBeNull()
    },
  )
})

describe('fingerprint', () => {
  it('is the SHA-256 of the endpoint in hex', async () => {
    expect(await fingerprint('abc')).toBe('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad')
  })
})

describe('browserLabel', () => {
  it.each([
    [firefox, 0, 'Firefox, Linux'],
    [iphone, 5, 'Safari, iPhone'],
    [mac, 0, 'Safari, macOS'],
    [mac, 5, 'Safari, iPad'],
    [edge, 0, 'Edge, Windows'],
    [android, 5, 'Chrome, Android'],
    ['', 0, 'Browser'],
  ])('names %s', (userAgent, touchPoints, label) => {
    expect(browserLabel(userAgent, touchPoints)).toBe(label)
  })

  it('tells an iPad from a Mac by the touch screen', () => {
    expect(isAppleMobile(mac, 0)).toBe(false)
    expect(isAppleMobile(mac, 5)).toBe(true)
    expect(isAppleMobile(iphone, 5)).toBe(true)
  })
})

describe('pushState', () => {
  const browser = {
    supported: true,
    appleMobile: false,
    standalone: false,
    permission: 'default' as NotificationPermission,
    listed: false,
  }
  it.each([
    [{}, 'off'],
    [{ listed: true }, 'on'],
    [{ permission: 'denied' as const, listed: true }, 'denied'],
    [{ supported: false }, 'unsupported'],
    [{ supported: false, appleMobile: true }, 'install'],
    [{ appleMobile: true, standalone: true }, 'off'],
  ])('is %o: %s', (change, state) => {
    expect(pushState({ ...browser, ...change })).toBe(state)
  })
})
