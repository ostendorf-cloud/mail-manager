// SPDX-License-Identifier: Elastic-2.0

import type { Schemas, Security } from '@mail-manager/api-client'
import { messageKey } from './message-key'

/** The port that belongs to each kind of encryption. */
export const ports: Record<Security, number> = { tls: 993, starttls: 143 }

export interface MailboxForm {
  name: string
  host: string
  security: Security
  username: string
  password: string
}

export type MailboxErrors = Partial<Record<keyof MailboxForm, string>>

const required = messageKey('form.required')

/** The message key of each field that is missing. */
export function checkMailbox(form: MailboxForm): MailboxErrors {
  const errors: MailboxErrors = {}
  for (const field of ['name', 'host', 'username'] as const) {
    if (form[field].trim() === '') errors[field] = required
  }
  if (form.password === '') errors.password = required
  return errors
}

/**
 * The message key when the sender address is no bare address. An empty field is one: it forgets the
 * choice. The server checks more strictly.
 */
export function checkSenderAddress(value: string): string | undefined {
  const address = value.trim()
  if (address === '' || /^[^\s<>,;]+@[^\s<>,;]+$/.test(address)) return undefined
  return messageKey('mailboxes.replies.invalidAddress')
}

/** The request. A password keeps its spaces, the other fields do not. */
export function mailboxRequest(form: MailboxForm): Schemas['MailboxCreate'] {
  return {
    name: form.name.trim(),
    host: form.host.trim(),
    port: ports[form.security],
    security: form.security,
    username: form.username.trim(),
    password: form.password,
  }
}
