// SPDX-License-Identifier: Elastic-2.0

import { useQueryCache } from '@pinia/colada'

/** The reads that an event of the stream makes stale, as prefixes of query keys. */
export const staleKeys = {
  messages: [['messages'], ['rules'], ['rule-suggestions']],
  mailboxes: [['mailboxes'], ['messages', 'day']],
  cleanup: [['cleanup']],
} as const

export type StreamEvent = keyof typeof staleKeys

const retryAfter = 10_000
// A sync sends many events in a short time. They lead to one read per second.
const collectFor = 1000

/**
 * Keeps the reads of the app current through the server-sent events of the person. The events
 * carry no content, so the reads run again. After a reconnect everything is read again, because the
 * stream has no replay.
 */
export function useLiveEvents() {
  const { $api, $settings } = useNuxtApp()
  const session = useSessionStore()
  const cache = useQueryCache()
  let stream: EventSource | null = null
  let retry: ReturnType<typeof setTimeout> | undefined
  let flush: ReturnType<typeof setTimeout> | undefined
  const waiting = new Set<StreamEvent>()
  let lost = false

  function refresh(event: StreamEvent) {
    waiting.add(event)
    flush ??= setTimeout(() => {
      flush = undefined
      for (const name of waiting) {
        for (const key of staleKeys[name]) void cache.invalidateQueries({ key: [...key] })
      }
      waiting.clear()
    }, collectFor)
  }

  function close() {
    clearTimeout(retry)
    stream?.close()
    stream = null
  }

  function open() {
    close()
    stream = new EventSource(`${$settings.api_url}/v1/events`, { withCredentials: true })
    stream.addEventListener('messages', () => refresh('messages'))
    stream.addEventListener('mailboxes', () => refresh('mailboxes'))
    stream.addEventListener('cleanup', () => refresh('cleanup'))
    stream.onopen = () => {
      if (lost) {
        refresh('messages')
        refresh('mailboxes')
        refresh('cleanup')
      }
      lost = false
    }
    stream.onerror = () => {
      lost = true
      // The browser reconnects by itself, except after an answer that is not a stream.
      if (stream?.readyState !== EventSource.CLOSED) return
      retry = setTimeout(() => {
        // Ask once, so that an ended session leads to the sign-in page.
        $api
          .GET('/v1/me')
          .catch(() => undefined)
          .finally(() => {
            if (session.me) open()
          })
      }, retryAfter)
    }
  }

  onMounted(() => {
    watch(
      () => session.me?.id,
      (id) => (id ? open() : close()),
      { immediate: true },
    )
  })
  onUnmounted(() => {
    close()
    clearTimeout(flush)
  })
}
