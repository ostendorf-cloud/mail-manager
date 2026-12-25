// SPDX-License-Identifier: Elastic-2.0

import type { APIRequestContext, Page } from '@playwright/test'
import { htmlSender } from './data.ts'
import { apiOrigin, expect, expectAccessible, expectNoSidewaysScroll, signIn, test } from './fixtures.ts'

test.beforeEach(async ({ context }) => {
  await signIn(context)
})

async function calls(request: APIRequestContext) {
  const response = await request.get(`${apiOrigin}/__mock/calls`)
  return (await response.json()) as { path: string; body: Record<string, unknown> }[]
}

async function scanned(page: Page) {
  await page.goto('/en-US/cleanup')
  await page.getByRole('button', { name: 'Read inbox' }).click()
  await expect(page.getByRole('heading', { name: 'Senders' })).toBeVisible()
}

const senderRows = (page: Page) => page.getByRole('list', { name: 'Senders' }).getByRole('listitem')

test('the inbox is read, and a delete shows its number before it runs', async ({ page, request }) => {
  await page.goto('/en-US')
  await page.getByRole('link', { name: 'Clean up' }).click()
  await expect(page.getByText('The inbox is not read yet')).toBeVisible()
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Read inbox' }).click()
  await expect(senderRows(page)).toHaveCount(2)
  await expect(senderRows(page).first()).toContainText('120 mails')
  await expect(senderRows(page).first()).toContainText('80 unread')
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Clean up news@shop.example.com' }).click()
  const form = page.getByRole('dialog', { name: 'Clean up mail of one sender' })
  await form.getByRole('combobox', { name: 'Action' }).selectOption({ label: 'Move to trash' })
  await expectAccessible(page)
  await form.getByRole('button', { name: 'Show number' }).click()
  const dialog = page.getByRole('alertdialog', { name: 'Move 120 mails to the trash?' })
  await expect(dialog).toContainText('Many providers empty the trash after a while')
  await expect(dialog).toContainText('Target folder: Trash')
  await expect(dialog.getByRole('listitem')).toContainText('<b>Issue</b> 52')
  expect((await calls(request)).map((call) => call.path)).not.toContainEqual(
    expect.stringContaining('/confirm'),
  )
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Move to trash' }).click()

  const cleanups = page.getByRole('region', { name: 'Cleanups' })
  await expect(cleanups).toContainText('100 of 120 mails done')
  await expectAccessible(page)
  await cleanups.getByRole('button', { name: 'Stop cleanup' }).click()
  await expect(cleanups).toContainText('stopped')
  const sent = await calls(request)
  expect(sent[1]!.body).toEqual({ kind: 'delete', sender_id: expect.any(String) })
  expect(sent.map((call) => call.path.split('/').pop())).toEqual(['scan', 'cleanups', 'confirm', 'stop'])
})

test('older mail needs a date', async ({ page, request }) => {
  await scanned(page)
  await page.getByRole('button', { name: 'Clean up older mail' }).click()
  const form = page.getByRole('dialog', { name: 'Clean up older mail' })
  await form.getByRole('button', { name: 'Show number' }).click()
  await expect(form.getByText('Fill in this field.')).toBeVisible()
  await form.getByLabel('Older than').fill('2026-06-01')
  await form.getByRole('button', { name: 'Show number' }).click()
  const dialog = page.getByRole('alertdialog', { name: 'Mark 150 messages as read?' })
  await expect(dialog).toContainText('Arrived before Jun 1, 2026.')
  expect((await calls(request))[1]!.body).toEqual({ kind: 'mark_read', older_than: '2026-06-01' })
})

test('without a trash folder, nothing is moved to the trash', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/no-trash`)
  await scanned(page)
  await page.getByRole('button', { name: 'Clean up news@shop.example.com' }).click()
  const form = page.getByRole('dialog')
  await expect(form.getByText('the mail server names no folder as its trash')).toBeVisible()
  await expect(form.getByRole('combobox', { name: 'Action' }).locator('option')).toHaveText([
    'Archive',
    'Move to a folder',
    'Mark as read',
  ])
})

test('without moving, mail can only be marked as read', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/no-move`)
  await scanned(page)
  await page.getByRole('button', { name: 'Clean up news@shop.example.com' }).click()
  const form = page.getByRole('dialog')
  await expect(form.getByText('This mail server cannot move mail')).toBeVisible()
  await expect(form.getByRole('combobox', { name: 'Action' }).locator('option')).toHaveText(['Mark as read'])
})

test('the addresses to unsubscribe are shown before one is opened', async ({ page }) => {
  await scanned(page)
  await expect(page.getByRole('button', { name: /^Unsubscribe/ })).toHaveCount(1)
  await page.getByRole('button', { name: 'Unsubscribe news@shop.example.com' }).click()
  const dialog = page.getByRole('dialog', { name: 'Unsubscribe' })
  await expect(dialog).toContainText('The sender learns of your visit')
  await expect(dialog).toContainText('https://shop.example.com/unsubscribe?reader=1')
  await expect(dialog).toContainText('mailto:leave@shop.example.com?subject=unsubscribe')
  const web = dialog.getByRole('link', { name: 'Open web page' })
  await expect(web).toHaveAttribute('href', 'https://shop.example.com/unsubscribe?reader=1')
  await expect(web).toHaveAttribute('target', '_blank')
  await expect(web).toHaveAttribute('rel', 'noopener noreferrer')
  await expect(dialog.getByRole('link', { name: 'Write mail' })).toHaveAttribute(
    'href',
    'mailto:leave@shop.example.com?subject=unsubscribe',
  )
  await expectAccessible(page)
})

test('HTML in a sender name appears as text', async ({ page }) => {
  await scanned(page)
  const row = senderRows(page).nth(1)
  await expect(row).toContainText(htmlSender)
  await expect(row.locator('img, b')).toHaveCount(0)
})

test('the chosen mailbox stays after a reload', async ({ page, request }) => {
  await scanned(page)
  await expect(page.getByRole('combobox', { name: 'Mailbox' })).toHaveCount(0)
  await request.post(`${apiOrigin}/__mock/second-mailbox`)
  await page.reload()
  await page.getByRole('combobox', { name: 'Mailbox' }).selectOption({ label: 'Work' })
  await expect(page).toHaveURL(/\?mailbox=/)
  await expect(page.getByText('The inbox is not read yet')).toBeVisible()
  await page.reload()
  await expect(page.getByRole('combobox', { name: 'Mailbox' }).locator('option:checked')).toHaveText('Work')
  await expect(page.getByText('The inbox is not read yet')).toBeVisible()
})

test('without a mailbox, the page leads to connecting one', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/empty`)
  await page.goto('/en-US/cleanup')
  await expect(page.getByText('No mailbox connected yet')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Connect mailbox' })).toBeVisible()
  await expectAccessible(page)
})

test.describe('at 360 px', () => {
  test.use({ viewport: { width: 360, height: 740 } })

  for (const locale of ['de-DE', 'en-US']) {
    test(`the cleanup and its dialogs fit in ${locale}`, async ({ page }) => {
      await page.goto(`/${locale}/cleanup`)
      await page.getByRole('button', { name: /^(Read inbox|Posteingang einlesen)$/ }).click()
      await expect(page.getByRole('list', { name: /^(Senders|Absender)$/ })).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
      await page.getByRole('button', { name: /(Clean up|Aufräumen) news@shop\.example\.com/ }).click()
      await page.getByRole('combobox').first().selectOption('delete')
      await page.getByRole('button', { name: /^(Show number|Anzahl anzeigen)$/ }).click()
      await expect(page.getByRole('alertdialog')).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
    })
  }
})
