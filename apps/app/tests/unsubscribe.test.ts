// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { safeMailUrl, safeWebUrl } from '../app/utils/unsubscribe'

describe('the addresses to unsubscribe', () => {
  it('keeps an https and a mailto address', () => {
    expect(safeWebUrl('https://example.com/u?r=1')).toBe('https://example.com/u?r=1')
    expect(safeMailUrl('mailto:leave@example.com?subject=unsubscribe')).toBe(
      'mailto:leave@example.com?subject=unsubscribe',
    )
  })

  it('drops every other scheme and user info', () => {
    for (const value of [
      undefined,
      '',
      'not an address',
      'http://example.com/u',
      'javascript:alert(1)',
      'data:text/html,x',
      'https://bank.example@evil.example/u',
    ]) {
      expect(safeWebUrl(value)).toBeUndefined()
      expect(safeMailUrl(value)).toBeUndefined()
    }
    expect(safeWebUrl('mailto:a@example.com')).toBeUndefined()
    expect(safeMailUrl('https://example.com')).toBeUndefined()
  })
})
