// SPDX-License-Identifier: Elastic-2.0

import { createApiClient } from '@mail-manager/api-client'

// Loads /config.json before the app starts and builds the API client from it.
export default defineNuxtPlugin({
  name: 'mail-manager-settings',
  async setup(nuxtApp) {
    let settings: RuntimeSettings
    try {
      settings = await loadSettings(fetch, useRuntimeConfig().app.baseURL)
    } catch (error) {
      throw createError({
        fatal: true,
        statusCode: 500,
        statusMessage: 'settings',
        message: error instanceof Error ? error.message : String(error),
      })
    }
    // A session that ended while the app was open leads to the sign-in page. The first question for
    // the session is answered by the route middleware.
    const onUnauthenticated = () => {
      void nuxtApp.runWithContext(() => {
        const session = useSessionStore()
        if (!session.me) return
        session.clear()
        const locale = (nuxtApp.$i18n as { locale: { value: string } }).locale.value
        void navigateTo(`/${locale}/sign-in`)
      })
    }
    return { provide: { settings, api: createApiClient(settings.api_url, { onUnauthenticated }) } }
  },
})
