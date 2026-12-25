// SPDX-License-Identifier: Elastic-2.0

// The example data of the mock API. The types are those of the contract.
import type {
  Cleanup,
  Group,
  Mailbox,
  MailboxScan,
  Message,
  Sender,
} from '../../../packages/api-client/src/index.ts'

export const timeZone = 'Europe/Berlin'

export const id = (value: number) => `01945c6e-7b3a-7c1e-9d2f-${String(value).padStart(12, '0')}`

export const today = () =>
  new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(
    new Date(),
  )

export const htmlSubject = '<img src=x onerror="alert(1)"> <b>Bold</b> subject'
export const htmlSummary = '<a href="https://evil.example.com">Click here</a> or write to boss@example.com'

export const longList = 'project.example.github.com'
export const shortList = 'announce.lists.example.org'

export interface StoredMessage extends Message {
  group: Group
  /** A Reply-To that is another address than the sender's. */
  reply_to?: string
}

export interface State {
  me: {
    id: string
    email: string
    name: string
    locale: 'en-US' | 'de-DE'
    time_zone: string
    model_configured: boolean
  }
  mailboxes: Mailbox[]
  messages: StoredMessage[]
  scan: MailboxScan
  senders: Sender[]
  cleanups: Cleanup[]
  noTrash?: boolean
}

export const mailboxId = id(1)

export const htmlSender = '<img src=x onerror="alert(1)"> <b>Bold</b> News'

/** The senders of the scan of the mock, the largest first. */
export const senders = (): Sender[] => [
  {
    id: id(30_001),
    sender_name: 'Weekly News',
    sender_address: 'news@shop.example.com',
    total: 120,
    unread: 80,
    oldest: '2026-01-05T08:00:00Z',
    newest: '2026-12-20T08:00:00Z',
    unsubscribable: true,
  },
  {
    id: id(30_002),
    sender_name: htmlSender,
    sender_address: 'letter@kitchen.example.org',
    total: 30,
    unread: 2,
    oldest: '2026-03-01T08:00:00Z',
    newest: '2026-12-01T08:00:00Z',
    unsubscribable: false,
  },
]

export function seed(): State {
  const messages: StoredMessage[] = []
  let number = 100
  function add(group: Group, values: Partial<StoredMessage> = {}) {
    number += 1
    const message: StoredMessage = {
      id: id(number),
      mailbox_id: mailboxId,
      sender_name: 'Jamie',
      sender_address: 'jamie@example.com',
      subject: `Message ${number}`,
      received_at: new Date().toISOString(),
      seen: false,
      in_inbox: true,
      recipients: [],
      state: values.list_id ? 'grouped' : 'summarized',
      group,
      ...(group === 'not_summarized' ? { state: 'failed' } : {}),
      ...(group !== 'not_summarized' && !values.list_id ? { category: group } : {}),
      ...values,
    }
    messages.push(message)
    return message
  }
  const propose = (kind: 'archive' | 'move' | 'mark_read') => ({
    id: id(number + 10_001),
    kind,
    ...(kind === 'move' ? { target_folder: 'Invoices' } : {}),
    proposed_by: 'model' as const,
    state: 'proposed' as const,
  })

  add('needs_you', {
    subject: 'Invoice 42',
    summary: 'An invoice of 42 euros is due on January 8.',
    model: 'llama3.2:3b',
    action: propose('move'),
  })
  add('needs_you', {
    subject: htmlSubject,
    summary: htmlSummary,
    action: propose('archive'),
    reply_to: 'replies@example.org',
  })
  add('info', {
    subject: 'Your parcel arrived',
    summary: 'The parcel is at the door.',
    action: {
      id: id(20_001),
      kind: 'archive',
      proposed_by: 'model',
      state: 'failed',
      error_code: 'move_not_supported',
    },
  })
  for (const state of ['done', 'obsolete', 'confirmed'] as const) {
    add('info', {
      subject: `Already ${state}`,
      summary: 'An older decision.',
      action: { id: id(number + 20_001), kind: 'mark_read', proposed_by: 'model', state },
    })
  }
  // More than one page of each kind that can be long.
  for (let n = 1; n <= 130; n++) {
    add('newsletter', {
      subject: `Offer ${n}`,
      summary: 'A sale.',
      action: propose(n % 2 ? 'archive' : 'mark_read'),
    })
  }
  add('automated', { subject: 'Backup finished', summary: 'The backup ran.', action: propose('mark_read') })
  for (let n = 1; n <= 230; n++) {
    add('automated', { subject: `Run ${n} failed`, list_id: longList, github_reason: 'ci_activity' })
  }
  for (let n = 1; n <= 3; n++) add('automated', { subject: `Release ${n}`, list_id: shortList })
  add('not_summarized', { subject: 'Hard to read' })

  return {
    scan: {},
    senders: [],
    cleanups: [],
    me: {
      id: id(2),
      email: 'alex@example.com',
      name: 'Alex Example',
      locale: 'en-US',
      time_zone: timeZone,
      model_configured: true,
    },
    mailboxes: [
      {
        id: mailboxId,
        name: 'Private',
        host: 'mail.example.com',
        port: 993,
        security: 'tls',
        username: 'alex@example.com',
        state: 'active',
        archive_folder: 'Archive',
        proposal_folders: ['Invoices'],
        move_supported: true,
        drafts_folder: 'Drafts',
        sender_address: 'alex@example.com',
        last_synced_at: new Date().toISOString(),
      },
    ],
    messages,
  }
}
