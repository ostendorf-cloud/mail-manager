// SPDX-License-Identifier: Elastic-2.0

/** Where a navigation goes, for a person with or without a session. Null lets it pass. */
export function guardTarget(path: string, locale: string, signedIn: boolean): string | null {
  const signIn = `/${locale}/sign-in`
  const onSignIn = /^\/[^/]+\/sign-in\/?$/.test(path)
  if (signedIn) return onSignIn ? `/${locale}` : null
  return onSignIn ? null : signIn
}
