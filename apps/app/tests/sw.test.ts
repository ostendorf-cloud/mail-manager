// SPDX-License-Identifier: Elastic-2.0

import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { describe, expect, it } from 'vitest'

const source = readFileSync(new URL('../public/sw.js', import.meta.url), 'utf8')

interface Window {
  url: string
  focus: () => Promise<void>
}

/** Runs the service worker of an app at the scope, with windows of these addresses. */
function worker(scope = 'https://app.example.com/', open: string[] = []) {
  const listeners = new Map<string, (event: unknown) => void>()
  const shown: { title: string; options: Record<string, unknown> }[] = []
  const focused: string[] = []
  const opened: string[] = []
  const windows: Window[] = open.map((url) => ({
    url,
    focus: async () => {
      focused.push(url)
    },
  }))
  const self = {
    addEventListener: (name: string, listener: (event: unknown) => void) => listeners.set(name, listener),
    registration: {
      scope,
      showNotification: async (title: string, options: Record<string, unknown>) => {
        shown.push({ title, options })
      },
    },
    clients: {
      matchAll: async () => windows,
      openWindow: async (url: string) => {
        opened.push(url)
      },
    },
  }
  runInNewContext(source, { self, URL })

  async function dispatch(name: string, event: Record<string, unknown>) {
    let pending: Promise<unknown> = Promise.resolve()
    listeners.get(name)!({ ...event, waitUntil: (promise: Promise<unknown>) => (pending = promise) })
    await pending
  }
  const push = (text: string) => dispatch('push', { data: { json: () => JSON.parse(text) } })
  const click = (path?: unknown) =>
    dispatch('notificationclick', { notification: { close: () => {}, data: { path } } })
  return { listeners, shown, focused, opened, push, click }
}

describe('sw.js', () => {
  it('handles a push and a click and nothing else', () => {
    expect([...worker().listeners.keys()].sort()).toEqual(['notificationclick', 'push'])
  })

  it('shows the texts of the payload', async () => {
    const { push, shown } = worker('https://example.com/mail/')
    await push(
      JSON.stringify({ title: 'Octo', body: 'Release', path: '/en-US/messages/1', tag: '1', lang: 'en-US' }),
    )
    expect(shown).toEqual([
      {
        title: 'Octo',
        options: {
          body: 'Release',
          tag: '1',
          lang: 'en-US',
          icon: 'https://example.com/mail/icons/icon-192.png',
          data: { path: '/en-US/messages/1' },
        },
      },
    ])
  })

  it.each(['not JSON', 'null', '{}'])('shows the name of the app for the payload %s', async (text) => {
    const { push, shown } = worker()
    await push(text)
    expect(shown.map((note) => note.title)).toEqual(['mail-manager'])
  })

  it('shows a notification for a push without a payload', async () => {
    const test = worker()
    let pending: Promise<unknown> = Promise.resolve()
    test.listeners.get('push')!({ data: null, waitUntil: (p: Promise<unknown>) => (pending = p) })
    await pending
    expect(test.shown.map((note) => note.title)).toEqual(['mail-manager'])
  })

  it('focuses a window that is at the target', async () => {
    const { click, focused, opened } = worker('https://app.example.com/', [
      'https://app.example.com/de-DE/rules',
      'https://app.example.com/de-DE',
    ])
    await click('/de-DE')
    expect(focused).toEqual(['https://app.example.com/de-DE'])
    expect(opened).toEqual([])
  })

  it('opens a window below the base path', async () => {
    const { click, focused, opened } = worker('https://example.com/mail/', ['https://example.com/mail/en-US'])
    await click('/en-US/messages/1')
    expect(focused).toEqual([])
    expect(opened).toEqual(['https://example.com/mail/en-US/messages/1'])
  })

  it.each([
    'https://evil.example.org/',
    '//evil.example.org',
    '/../other',
    '/%2e%2e/other',
    'en-US',
    undefined,
    7,
  ])('opens the start page for the target %s', async (path) => {
    const { click, opened } = worker('https://example.com/mail/')
    await click(path)
    expect(opened).toHaveLength(1)
    expect(opened[0]!.startsWith('https://example.com/mail/')).toBe(true)
    expect(opened[0]).not.toContain('/other')
  })
})
