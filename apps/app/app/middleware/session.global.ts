// SPDX-License-Identifier: Elastic-2.0

// Without a session every page goes to the sign-in page of the active locale. When the API cannot
// be reached, a retry view replaces the page.
export default defineNuxtRouteMiddleware(async (to) => {
  const nuxtApp = useNuxtApp()
  // The settings failed to load. The error page of the app is already showing.
  if (!nuxtApp.$api) return
  // The first visit of `/` is redirected to a locale by the i18n module.
  if (to.path === '/') return
  const session = useSessionStore()
  let signedIn: boolean
  try {
    signedIn = (await session.load()) !== null
  } catch {
    throw createError({ fatal: true, statusCode: 503, statusMessage: 'unreachable' })
  }
  const locale = to.path.split('/')[1] ?? 'en-US'
  const target = guardTarget(to.path, locale, signedIn)
  if (target) return navigateTo(target)
})
