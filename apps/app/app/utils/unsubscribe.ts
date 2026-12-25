// SPDX-License-Identifier: Elastic-2.0

// A sender writes these addresses, so the app checks them too before it makes a link of one.

/** The address when it is an https address without user info, else nothing. */
export function safeWebUrl(value: string | undefined): string | undefined {
  if (!value || !URL.canParse(value)) return undefined
  const url = new URL(value)
  return url.protocol === 'https:' && !url.username && !url.password ? value : undefined
}

/** The address when it is a mailto address, else nothing. */
export function safeMailUrl(value: string | undefined): string | undefined {
  if (!value || !URL.canParse(value)) return undefined
  return new URL(value).protocol === 'mailto:' ? value : undefined
}
