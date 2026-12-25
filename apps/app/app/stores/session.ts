// SPDX-License-Identifier: Elastic-2.0

import { useQueryCache } from '@pinia/colada'
import { defineStore } from 'pinia'
import { ref } from 'vue'
import { ApiError, type Me } from '@mail-manager/api-client'

// The session of the person, filled from GET /v1/me.
export const useSessionStore = defineStore('session', () => {
  const me = ref<Me | null>(null)
  const loaded = ref(false)
  let pending: Promise<Me | null> | null = null

  async function read(): Promise<Me | null> {
    const { $api } = useNuxtApp()
    try {
      const { data } = await $api.GET('/v1/me')
      me.value = data ?? null
    } catch (error) {
      if (!(error instanceof ApiError && error.status === 401)) throw error
      me.value = null
    }
    loaded.value = true
    return me.value
  }

  /** Returns the person. Asks the API once, then answers from memory. */
  function load(): Promise<Me | null> {
    if (loaded.value) return Promise.resolve(me.value)
    pending ??= read().finally(() => {
      pending = null
    })
    return pending
  }

  /** Takes over the person as the API returned it after a change. */
  function set(value: Me) {
    me.value = value
  }

  /** Forgets the session and the data that was read with it. */
  function clear() {
    me.value = null
    const cache = useQueryCache()
    for (const entry of cache.getEntries()) cache.remove(entry)
  }

  /**
   * Stops the notifications of this browser, ends the session on the server, then forgets it. Throws
   * when the server does not answer. An expired session leaves the notifications on.
   */
  async function signOut() {
    const { $api } = useNuxtApp()
    await forgetThisBrowser()
    await $api.POST('/v1/auth/logout')
    clear()
  }

  return { me, load, set, clear, signOut }
})
