// SPDX-License-Identifier: Elastic-2.0

import type { PushBrowser } from '@mail-manager/api-client'

// The push subscription of this browser. The service worker is public/sw.js below the base path.

export function pushSupported(): boolean {
  return 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window
}

async function currentSubscription(): Promise<PushSubscription | null> {
  if (!pushSupported()) return null
  const base = useRuntimeConfig().app.baseURL
  const registration = await navigator.serviceWorker.getRegistration(base)
  return (await registration?.pushManager.getSubscription()) ?? null
}

/** The fingerprint of the subscription of this browser, or null without one. */
export async function ownFingerprint(): Promise<string | null> {
  const subscription = await currentSubscription()
  return subscription ? await fingerprint(subscription.endpoint) : null
}

/** Ends the subscription of this browser. The push service then reports it as gone. */
export async function endSubscription(): Promise<void> {
  try {
    await (await currentSubscription())?.unsubscribe()
  } catch {
    // A browser that refuses keeps it. It goes when the person blocks notifications.
  }
}

/**
 * Makes a new subscription for the key of the server. An old one ends first, so this also works
 * after the key changed. Returns null when the browser left a part out.
 */
export async function subscribeBrowser(key: string) {
  const base = useRuntimeConfig().app.baseURL
  await navigator.serviceWorker.register(`${base}sw.js`, { scope: base })
  const registration = await navigator.serviceWorker.ready
  await (await registration.pushManager.getSubscription())?.unsubscribe()
  const subscription = await registration.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: keyBytes(key),
  })
  return subscriptionBody(subscription.toJSON(), browserLabel(navigator.userAgent, navigator.maxTouchPoints))
}

/**
 * Deletes the entry of this browser on the server and ends its subscription, before a sign-out.
 * Throws when the server does not answer.
 */
export async function forgetThisBrowser(): Promise<void> {
  const own = await ownFingerprint().catch(() => null)
  if (!own) return
  const { $api } = useNuxtApp()
  const list: PushBrowser[] = body(await $api.GET('/v1/push-subscriptions')).items
  const entry = list.find((browser) => browser.fingerprint === own)
  if (entry) {
    await $api.DELETE('/v1/push-subscriptions/{subscription_id}', {
      params: { path: { subscription_id: entry.id } },
    })
  }
  await endSubscription()
}

/**
 * In a browser that two people use, a subscription that is not in the list of the signed-in person
 * is the one of the other. It ends, and the server removes their entry at the next push. This runs
 * once, after the list was read, and never after an error.
 */
export function useForeignSubscriptionGuard() {
  const session = useSessionStore()
  const list = usePushSubscriptionsQuery(() => Boolean(session.me?.push_public_key))
  let checked = false
  watch(
    () => (list.status.value === 'success' ? list.data.value : undefined),
    async (browsers) => {
      if (!browsers || checked) return
      checked = true
      const own = await ownFingerprint().catch(() => null)
      if (own && !browsers.some((browser) => browser.fingerprint === own)) await endSubscription()
    },
    { immediate: true },
  )
}
