// SPDX-License-Identifier: Elastic-2.0

// The invented day of the screenshots on the landing page, in both languages. The test data of
// data.ts is no picture: it holds HTML as subjects and hundreds of generated mails. Every address
// here is below example.com, example.org or example.net.
import { id, seed, today, type State, type StoredMessage } from './data.ts'
import type { Group } from '../../../packages/api-client/src/index.ts'

type Locale = 'en-US' | 'de-DE'

interface Mail {
  group: Group
  sender: string
  address: string
  subject: Record<Locale, string>
  summary: Record<Locale, string>
  time: string
  proposal?: 'archive' | 'move'
}

const list = 'garden.lists.example.org'

const mails: Mail[] = [
  {
    group: 'needs_you',
    sender: 'Robin Keller',
    address: 'robin@example.com',
    subject: { 'en-US': 'Dinner on Saturday?', 'de-DE': 'Essen am Samstag?' },
    summary: {
      'en-US': 'Robin asks whether Saturday at 7 pm works and wants an answer by Thursday.',
      'de-DE': 'Robin fragt, ob Samstag um 19 Uhr passt, und bittet bis Donnerstag um Antwort.',
    },
    time: '09:42',
  },
  {
    group: 'needs_you',
    sender: 'Kim Berger',
    address: 'kim@example.net',
    subject: { 'en-US': 'Signature for the lease', 'de-DE': 'Unterschrift für den Mietvertrag' },
    summary: {
      'en-US': 'The new lease is attached and needs your signature before the end of the month.',
      'de-DE': 'Der neue Mietvertrag hängt an und braucht bis Monatsende deine Unterschrift.',
    },
    time: '08:15',
  },
  {
    group: 'info',
    sender: 'City Power',
    address: 'billing@power.example.com',
    subject: { 'en-US': 'Your invoice for December', 'de-DE': 'Deine Rechnung für Dezember' },
    summary: {
      'en-US': '48.20 euros are collected from your account on January 8.',
      'de-DE': '48,20 Euro werden am 8. Januar von deinem Konto abgebucht.',
    },
    time: '07:58',
    proposal: 'move',
  },
  {
    group: 'info',
    sender: 'Parcel Service',
    address: 'status@parcel.example.org',
    subject: { 'en-US': 'Your parcel arrived', 'de-DE': 'Dein Paket ist da' },
    summary: {
      'en-US': 'The parcel is in locker 12 and can be picked up for seven days.',
      'de-DE': 'Das Paket liegt in Fach 12 und kann sieben Tage lang abgeholt werden.',
    },
    time: '07:31',
    proposal: 'archive',
  },
  {
    group: 'info',
    sender: 'Town Library',
    address: 'library@town.example.org',
    subject: { 'en-US': 'Two books are due soon', 'de-DE': 'Zwei Bücher sind bald fällig' },
    summary: {
      'en-US': 'Both loans end on January 4 and can be renewed once.',
      'de-DE': 'Beide Ausleihen enden am 4. Januar und lassen sich einmal verlängern.',
    },
    time: '06:50',
  },
  {
    group: 'newsletter',
    sender: 'Kitchen Letter',
    address: 'letter@kitchen.example.org',
    subject: { 'en-US': 'Five soups for cold days', 'de-DE': 'Fünf Suppen für kalte Tage' },
    summary: {
      'en-US': 'Recipes for soups with winter vegetables.',
      'de-DE': 'Rezepte für Suppen mit Wintergemüse.',
    },
    time: '06:30',
    proposal: 'archive',
  },
  {
    group: 'newsletter',
    sender: 'Bike Shop',
    address: 'news@bikes.example.com',
    subject: { 'en-US': 'Winter sale: 20% off lights', 'de-DE': 'Winteraktion: 20 % auf Licht' },
    summary: {
      'en-US': 'Bike lights cost 20 percent less until Sunday.',
      'de-DE': 'Fahrradlicht kostet bis Sonntag 20 Prozent weniger.',
    },
    time: '06:05',
    proposal: 'archive',
  },
  {
    group: 'automated',
    sender: 'Backup',
    address: 'backup@server.example.net',
    subject: { 'en-US': 'Backup finished', 'de-DE': 'Sicherung abgeschlossen' },
    summary: {
      'en-US': 'The nightly backup ran without errors.',
      'de-DE': 'Die nächtliche Sicherung lief ohne Fehler.',
    },
    time: '03:00',
    proposal: 'archive',
  },
]

const listSubjects: Record<Locale, string[]> = {
  'en-US': ['Seed swap in March', 'Re: Seed swap in March', 'Who has a shredder?', 'Minutes of December'],
  'de-DE': [
    'Saatguttausch im März',
    'Re: Saatguttausch im März',
    'Wer hat einen Häcksler?',
    'Protokoll Dezember',
  ],
}

/** The state of the mock with one invented day in one language. */
export function exampleDay(locale: Locale): State {
  const state = seed()
  const german = locale === 'de-DE'
  const folder = german ? 'Rechnungen' : 'Invoices'
  const archive = german ? 'Archiv' : 'Archive'
  const mailbox = state.mailboxes[0]!
  const base = (number: number, time: string) => ({
    id: id(number),
    mailbox_id: mailbox.id,
    received_at: new Date(`${today()}T${time}:00+01:00`).toISOString(),
    seen: false,
    in_inbox: true,
    recipients: [],
  })
  // Done files into the archive, as the server answers without a rule or a remembered folder.
  const done = (warning: boolean): NonNullable<StoredMessage['done']> => ({
    move_supported: true,
    archive_folder: archive,
    folder: archive,
    source: 'archive',
    available: true,
    warning,
  })
  const day: StoredMessage[] = mails.map((mail, index) => ({
    ...base(200 + index, mail.time),
    sender_name: mail.sender,
    sender_address: mail.address,
    subject: mail.subject[locale],
    summary: mail.summary[locale],
    state: 'summarized',
    group: mail.group,
    category: mail.group as StoredMessage['category'],
    done: done(mail.group === 'needs_you'),
    ...(mail.proposal
      ? {
          action: {
            id: id(20_200 + index),
            kind: mail.proposal,
            ...(mail.proposal === 'move' ? { target_folder: folder } : {}),
            proposed_by: 'model' as const,
            state: 'proposed' as const,
          },
        }
      : {}),
  }))
  listSubjects[locale].forEach((subject, index) => {
    day.push({
      ...base(300 + index, `05:${10 + index}`),
      sender_name: 'Alex Winter',
      sender_address: 'alex.winter@example.net',
      subject,
      list_id: list,
      state: 'grouped',
      group: 'automated',
      done: done(false),
    })
  })
  return {
    ...state,
    me: { ...state.me, name: 'Sam Example', email: 'sam@example.com', locale },
    mailboxes: [
      {
        ...mailbox,
        name: german ? 'Privat' : 'Private',
        username: 'sam@example.com',
        sender_address: 'sam@example.com',
        archive_folder: archive,
        proposal_folders: [folder],
      },
    ],
    folders: [archive, 'Drafts', folder, 'Trash'],
    messages: day,
  }
}
