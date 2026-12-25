// SPDX-License-Identifier: Elastic-2.0

import type { PushSubscriptionCreate } from '@mail-manager/api-client'

/** The bytes of the key of the server, which comes in the Base64 URL form. */
export function keyBytes(key: string): Uint8Array<ArrayBuffer> {
  const text = atob(key.replaceAll('-', '+').replaceAll('_', '/'))
  return Uint8Array.from(text, (character) => character.charCodeAt(0))
}

/** The body that stores a subscription of the browser, or null when the browser left a part out. */
export function subscriptionBody(
  subscription: { endpoint?: string; keys?: Record<string, string> },
  label: string,
): PushSubscriptionCreate | null {
  const { endpoint, keys } = subscription
  if (!endpoint || !keys?.p256dh || !keys.auth) return null
  return { endpoint, p256dh: keys.p256dh, auth: keys.auth, label }
}

/** The SHA-256 of the endpoint in hex, with which a browser finds its entry in the list. */
export async function fingerprint(endpoint: string): Promise<string> {
  const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(endpoint))
  return Array.from(new Uint8Array(hash), (byte) => byte.toString(16).padStart(2, '0')).join('')
}

// The first that matches wins: many browsers name Chrome and Safari too.
const browsers: [RegExp, string][] = [
  [/Edg(e|A|iOS)?\//, 'Edge'],
  [/OPR\/|OPiOS\//, 'Opera'],
  [/SamsungBrowser\//, 'Samsung Internet'],
  [/Firefox\/|FxiOS\//, 'Firefox'],
  [/Chrome\/|CriOS\//, 'Chrome'],
  [/Safari\//, 'Safari'],
]
const systems: [RegExp, string][] = [
  [/iPhone/, 'iPhone'],
  [/iPad/, 'iPad'],
  [/Android/, 'Android'],
  [/Windows/, 'Windows'],
  [/CrOS/, 'ChromeOS'],
  [/Mac OS X|Macintosh/, 'macOS'],
  [/Linux/, 'Linux'],
]

/** An iPad with the view of a desktop says it is a Mac, but a Mac has no touch screen. */
export function isAppleMobile(userAgent: string, touchPoints: number): boolean {
  return /iPhone|iPad|iPod/.test(userAgent) || (/Macintosh/.test(userAgent) && touchPoints > 1)
}

/** A short name of a browser and its system, such as "Firefox, Linux". */
export function browserLabel(userAgent: string, touchPoints = 0): string {
  const find = (names: [RegExp, string][]) => names.find(([pattern]) => pattern.test(userAgent))?.[1]
  const system = /Macintosh/.test(userAgent) && isAppleMobile(userAgent, touchPoints) ? 'iPad' : find(systems)
  return [find(browsers) ?? 'Browser', system].filter(Boolean).join(', ')
}

export type PushState = 'unsupported' | 'install' | 'denied' | 'off' | 'on'

/** What this browser can do, and whether it gets the notifications of the signed-in person. */
export function pushState(browser: {
  supported: boolean
  appleMobile: boolean
  standalone: boolean
  permission: NotificationPermission
  listed: boolean
}): PushState {
  // An iPhone or iPad has web push only for an app on the home screen.
  if (browser.appleMobile && !browser.standalone) return 'install'
  if (!browser.supported) return 'unsupported'
  if (browser.permission === 'denied') return 'denied'
  return browser.listed ? 'on' : 'off'
}
