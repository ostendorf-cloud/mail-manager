// SPDX-License-Identifier: Elastic-2.0

import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

for (const [locale, title, button, imprint] of [
  ['en-US', 'Sign in', 'Sign in', /Imprint/],
  ['de-DE', 'Anmelden', 'Anmelden', /Impressum/],
] as const) {
  test(`a person without a session signs in, in ${locale}`, async ({ page }) => {
    await page.goto(`/${locale}`)
    await expect(page).toHaveURL(new RegExp(`/${locale}/sign-in$`))
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(title)
    await expect(page.getByRole('link', { name: imprint })).toHaveAttribute(
      'href',
      'https://example.com/imprint',
    )
    await expectAccessible(page)
    await page.getByRole('link', { name: button, exact: true }).click()
    await expect(page).toHaveURL(new RegExp(`/${locale}/days/`))
  })
}

test.describe('signed in', () => {
  test.beforeEach(async ({ context }) => {
    await signIn(context)
  })

  test('an empty start leads to connecting a mailbox', async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/empty`)
    await page.goto('/en-US')
    await expect(page.getByText('No mailbox connected yet')).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('main').getByRole('link', { name: 'Connect mailbox' }).click()
    const dialog = page.getByRole('dialog', { name: 'Connect a mailbox' })
    await dialog.getByRole('button', { name: 'Connect mailbox' }).click()
    await expect(dialog.getByText('Fill in this field.')).toHaveCount(4)
    await dialog.getByRole('textbox', { name: 'Name', exact: true }).fill('Work')
    await dialog.getByRole('textbox', { name: 'IMAP server' }).fill('imap.example.com')
    await dialog.getByRole('combobox', { name: 'Encryption' }).selectOption('starttls')
    await dialog.getByRole('textbox', { name: 'User name' }).fill('alex')
    await dialog.getByLabel('Password', { exact: true }).fill('secret')
    await expectAccessible(page)
    await dialog.getByRole('button', { name: 'Connect mailbox' }).click()
    await expect(page.getByRole('heading', { level: 2, name: 'Work' })).toBeVisible()
    await expect(page.getByRole('main')).toContainText('imap.example.com:143')
  })

  test.describe('refused', () => {
    test.use({ allowStatuses: [401, 422] })

    test('a refused sign-in keeps the input', async ({ page }) => {
      await page.goto('/en-US/mailboxes?connect=1')
      const dialog = page.getByRole('dialog')
      await dialog.getByRole('textbox', { name: 'Name', exact: true }).fill('Work')
      await dialog.getByRole('textbox', { name: 'IMAP server' }).fill('imap.example.com')
      await dialog.getByRole('textbox', { name: 'User name' }).fill('alex')
      await dialog.getByLabel('Password', { exact: true }).fill('wrong')
      await dialog.getByRole('button', { name: 'Connect mailbox' }).click()
      await expect(dialog.getByRole('alert')).toContainText('The mail server refused the sign-in.')
      await expect(dialog.getByRole('textbox', { name: 'IMAP server' })).toHaveValue('imap.example.com')
    })
  })

  test('folders, password, sync and removal of a mailbox', async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/sign-in-failed`)
    await page.goto('/en-US/mailboxes')
    await expect(page.getByRole('main')).toContainText('Sign-in failed')
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Change password Private' }).click()
    await page.getByRole('dialog').getByLabel('New password').fill('new')
    await page.getByRole('dialog').getByRole('button', { name: 'Change password' }).click()
    await expect(page.getByRole('main')).toContainText('Connected')

    await page.getByRole('button', { name: 'Choose folders Private' }).click()
    const folders = page.getByRole('dialog', { name: 'Folders of Private' })
    await folders.getByRole('checkbox', { name: 'Travel' }).click()
    await folders.getByRole('combobox', { name: 'Archive folder' }).selectOption('')
    await expectAccessible(page)
    await folders.getByRole('button', { name: 'Save folders' }).click()
    await expect(page.getByRole('main')).toContainText('Invoices, Travel')

    await page.getByRole('button', { name: 'Sync now Private' }).click()
    await expect(page.getByText('Looking for new mail in Private.')).toBeVisible()
    await page.getByRole('button', { name: 'Remove mailbox Private' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Remove mailbox' }).click()
    await expect(page.getByText('No mailbox connected yet')).toBeVisible()
  })

  test('the settings change the time zone and the language', async ({ page, request }) => {
    await page.goto('/en-US/settings')
    await expect(page.getByRole('main')).toContainText('alex@example.com')
    await expectAccessible(page)
    await page.getByRole('combobox', { name: 'Time zone' }).selectOption('America/New_York')
    await page.getByRole('button', { name: 'Save time zone' }).click()
    await expect(page.getByText('The time zone is saved.')).toBeVisible()
    await page.getByRole('radio', { name: 'Deutsch' }).click()
    await expect(page).toHaveURL(/\/de-DE\/settings$/)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Einstellungen')
    await expect
      .poll(async () =>
        (await (await request.get(`${apiOrigin}/__mock/calls`)).json()).map((c: { body: unknown }) => c.body),
      )
      .toEqual([{ time_zone: 'America/New_York' }, { locale: 'de-DE' }])
  })

  test('sign out ends the session', async ({ page }) => {
    await page.goto('/en-US/settings')
    await page.getByRole('button', { name: /Alex Example/ }).click()
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(/\/en-US\/sign-in$/)
  })

  test('deleting the account asks first and leads to the sign-in', async ({ page, request }) => {
    await page.goto('/en-US/settings')
    await page.getByRole('button', { name: 'Delete account' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete account' }).click()
    await expect(page).toHaveURL(/\/en-US\/sign-in$/)
    const sent = (await (await request.get(`${apiOrigin}/__mock/calls`)).json()) as { method: string }[]
    expect(sent.map((call) => call.method)).toEqual(['DELETE'])
  })
})
