// SPDX-License-Identifier: Elastic-2.0

import type { APIRequestContext, Page } from '@playwright/test'
import { htmlSubject } from './data.ts'
import { apiOrigin, expect, expectAccessible, expectNoSidewaysScroll, signIn, test } from './fixtures.ts'

test.beforeEach(async ({ context }) => {
  await signIn(context)
})

async function calls(request: APIRequestContext) {
  const response = await request.get(`${apiOrigin}/__mock/calls`)
  return (await response.json()) as { method: string; path: string; body: Record<string, unknown> }[]
}

async function open(page: Page, locale: string, subject: string) {
  await page.goto(`/${locale}`)
  await page.getByRole('link', { name: subject }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(subject)
}

const headers = {
  'Access-Control-Allow-Origin': process.env.E2E_APP_ORIGIN!,
  'Access-Control-Allow-Credentials': 'true',
}

for (const words of [
  {
    locale: 'en-US',
    note: 'Note for the model',
    propose: 'Propose reply',
    text: 'Text of the reply',
    save: 'Save as draft',
    saved: 'Saved as a draft in the folder Drafts.',
  },
  {
    locale: 'de-DE',
    note: 'Hinweis an das Modell',
    propose: 'Antwort vorschlagen',
    text: 'Text der Antwort',
    save: 'Als Entwurf speichern',
    saved: 'Als Entwurf im Ordner Drafts gespeichert.',
  },
]) {
  test(`a reply is proposed, edited and saved as a draft in ${words.locale}`, async ({ page, request }) => {
    await page.setViewportSize({ width: 360, height: 740 })
    await open(page, words.locale, 'Invoice 42')
    await page.getByLabel(words.note).fill('Accept it.')
    await page.getByRole('button', { name: words.propose }).click()
    const text = page.getByLabel(words.text)
    await expect(text).toHaveValue('Hello,\n\nThursday suits me. Accept it.')
    await expect(page.getByRole('main')).toContainText('Re: Invoice 42')
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)

    await text.fill('See you on Thursday.')
    const save = page.getByRole('button', { name: words.save })
    await save.click()
    await expect(page.getByRole('main')).toContainText(words.saved)
    await expect(save).toBeDisabled()
    await expectAccessible(page)
    await text.fill('See you on Friday.')
    await expect(save).toBeEnabled()

    const sent = (await calls(request)).filter((call) => call.path.endsWith('/drafts'))
    expect(sent.map((call) => call.body)).toEqual([{ text: 'See you on Thursday.' }])
  })
}

test('another Reply-To is named with both addresses', async ({ page }) => {
  await open(page, 'en-US', htmlSubject)
  await page.getByRole('button', { name: 'Propose reply' }).click()
  await expect(page.getByRole('alert')).toContainText(
    'The reply goes to replies@example.org, not to the sender jamie@example.com.',
  )
  await expectAccessible(page)
})

test('a new proposal asks before it replaces an edited text', async ({ page }) => {
  await open(page, 'en-US', 'Invoice 42')
  await page.getByRole('button', { name: 'Propose reply' }).click()
  const text = page.getByLabel('Text of the reply')
  await text.fill('My own words.')
  await page.getByRole('button', { name: 'Propose again' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click()
  await expect(text).toHaveValue('My own words.')
  await page.getByRole('button', { name: 'Propose again' }).click()
  await page.getByRole('button', { name: 'Replace text' }).click()
  await expect(text).toHaveValue('Hello,\n\nThursday suits me.')
})

test.describe('a failure', () => {
  test.use({ allowStatuses: [401, 409, 502] })

  test('keeps note and text, and leads to the mailboxes', async ({ page }) => {
    await open(page, 'en-US', 'Invoice 42')
    await page.getByLabel('Note for the model').fill('Accept it.')
    await page.getByRole('button', { name: 'Propose reply' }).click()
    const text = page.getByLabel('Text of the reply')
    await text.fill('My own words.')

    await page.route(`${apiOrigin}/v1/messages/*/drafts`, (route) =>
      route.fulfill({ status: 409, headers, json: { title: 'x', status: 409, code: 'drafts_unknown' } }),
    )
    await page.getByRole('button', { name: 'Save as draft' }).click()
    await expect(page.getByRole('alert')).toContainText('No drafts folder is chosen')
    await page.route(`${apiOrigin}/v1/messages/*/reply-proposals`, (route) =>
      route.fulfill({ status: 502, headers, json: { title: 'x', status: 502, code: 'model_unusable' } }),
    )
    await page.getByRole('button', { name: 'Propose again' }).click()
    await page.getByRole('button', { name: 'Replace text' }).click()
    await expect(page.getByRole('alert')).toContainText('The answer of the model cannot be used.')
    await expect(text).toHaveValue('My own words.')
    await expect(page.getByLabel('Note for the model')).toHaveValue('Accept it.')

    await page.getByRole('button', { name: 'Save as draft' }).click()
    await page.getByRole('link', { name: 'Open mailboxes' }).click()
    await expect(page).toHaveURL(/\/en-US\/mailboxes$/)
  })
})

test('without a model no reply is offered', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/no-model`)
  await open(page, 'en-US', 'Invoice 42')
  await expect(page.getByRole('button', { name: 'Show mail' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Propose reply' })).toHaveCount(0)
})

for (const words of [
  {
    locale: 'en-US',
    open: 'Replies Private',
    address: 'Sender address',
    folder: 'Drafts folder',
    save: 'Save settings',
  },
  {
    locale: 'de-DE',
    open: 'Antworten Private',
    address: 'Absenderadresse',
    folder: 'Entwurfsordner',
    save: 'Einstellungen speichern',
  },
]) {
  test(`sender address and drafts folder are set in ${words.locale}`, async ({ page, request }) => {
    await page.setViewportSize({ width: 360, height: 740 })
    await page.goto(`/${words.locale}/mailboxes`)
    await page.getByRole('button', { name: words.open }).click()
    const dialog = page.getByRole('dialog')
    const address = dialog.getByLabel(words.address)
    await expect(address).toHaveValue('alex@example.com')
    await expect(dialog.getByLabel(words.folder)).toHaveValue('Drafts')
    await expectAccessible(page)

    await address.fill('Alex <alex@example.com>')
    await dialog.getByRole('button', { name: words.save }).click()
    await expect(address).toHaveAttribute('aria-invalid', 'true')

    await address.fill('alias@example.com')
    await dialog.getByLabel(words.folder).selectOption('Travel')
    await dialog.getByRole('button', { name: words.save }).click()
    await expect(dialog).toHaveCount(0)
    await expect(page.getByRole('main')).toContainText('alias@example.com')
    await expectNoSidewaysScroll(page)
    const sent = (await calls(request)).filter((call) => call.method === 'PATCH')
    expect(sent.map((call) => call.body)).toEqual([
      { sender_address: 'alias@example.com', drafts_folder: 'Travel' },
    ])
  })
}
