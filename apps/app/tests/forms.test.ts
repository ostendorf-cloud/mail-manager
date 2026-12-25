// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { draftsFolderNames, folderNames } from '../app/utils/folders'
import { checkMailbox, checkSenderAddress, mailboxRequest } from '../app/utils/mailbox-form'
import { guardTarget } from '../app/utils/session-guard'

const form = {
  name: ' Work ',
  host: ' imap.example.com ',
  security: 'starttls' as const,
  username: 'alex',
  password: ' secret ',
}

describe('the form of a mailbox', () => {
  it('takes the port from the encryption and keeps the spaces of the password only', () => {
    expect(mailboxRequest(form)).toEqual({
      name: 'Work',
      host: 'imap.example.com',
      port: 143,
      security: 'starttls',
      username: 'alex',
      password: ' secret ',
    })
    expect(mailboxRequest({ ...form, security: 'tls' }).port).toBe(993)
  })

  it('names each empty field', () => {
    expect(checkMailbox(form)).toEqual({})
    expect(Object.keys(checkMailbox({ ...form, name: ' ', password: '' }))).toEqual(['name', 'password'])
  })
})

describe('the drafts folder', () => {
  it('keeps a chosen one that the server no longer lists', () => {
    const folders = [{ name: 'Drafts', archive: false, trash: false, drafts: true }]
    expect(draftsFolderNames(folders, { drafts_folder: 'Old' } as never)).toEqual(['Drafts', 'Old'])
    expect(draftsFolderNames(folders, {} as never)).toEqual(['Drafts'])
  })
})

describe('the sender address', () => {
  it('is a bare address or nothing', () => {
    for (const value of ['', ' a@example.com ']) expect(checkSenderAddress(value)).toBeUndefined()
    for (const value of ['alex', 'Alex <a@example.com>', 'a@example.com, b@example.com']) {
      expect(checkSenderAddress(value)).toBe('mailboxes.replies.invalidAddress')
    }
  })
})

describe('folderNames', () => {
  it('keeps a chosen folder that the server no longer lists', () => {
    const mailbox = { proposal_folders: ['Old'], archive_folder: 'Archive' }
    const folders = [{ name: 'Archive', archive: true, trash: false, drafts: false }]
    expect(folderNames(folders, mailbox as never)).toEqual(['Archive', 'Old'])
  })
})

describe('guardTarget', () => {
  it('sends a person without a session to the sign-in page and back with one', () => {
    expect(guardTarget('/de-DE/days/2026-12-25', 'de-DE', false)).toBe('/de-DE/sign-in')
    expect(guardTarget('/de-DE/sign-in', 'de-DE', false)).toBeNull()
    expect(guardTarget('/de-DE/sign-in', 'de-DE', true)).toBe('/de-DE')
  })
})
