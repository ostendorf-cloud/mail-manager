// SPDX-License-Identifier: Elastic-2.0

// The service worker of mail-manager. It shows the notification of a web push and opens its page on a
// click. It has no fetch handler and keeps no cache.

const appName = 'mail-manager'

/** The text of a push, or null when it cannot be read. */
function read(data) {
  try {
    const payload = data.json()
    return typeof payload.title === 'string' ? payload : null
  } catch {
    return null
  }
}

/** The address of a path of the app below its base path. Everything else leads to the start page. */
function target(path, scope) {
  if (typeof path !== 'string' || !path.startsWith('/')) return scope
  const url = new URL('.' + path, scope).href
  return url.startsWith(scope) ? url : scope
}

self.addEventListener('push', (event) => {
  const payload = read(event.data)
  // A browser requires a notification for every push, so one that cannot be read shows one too.
  event.waitUntil(
    self.registration.showNotification(payload ? payload.title : appName, {
      body: payload?.body,
      tag: payload?.tag,
      lang: payload?.lang,
      icon: new URL('icons/icon-192.png', self.registration.scope).href,
      data: { path: payload?.path },
    }),
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const url = target(event.notification.data?.path, self.registration.scope)
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windows) => {
      const open = windows.find((client) => client.url === url)
      return open ? open.focus() : self.clients.openWindow(url)
    }),
  )
})
