// SPDX-License-Identifier: Elastic-2.0

import type { APIRequestContext } from '@playwright/test'
import { ownLists } from './data.ts'
import { apiOrigin, expect, expectAccessible, expectNoSidewaysScroll, signIn, test } from './fixtures.ts'

test.beforeEach(async ({ context }) => {
  await signIn(context)
})

async function calls(request: APIRequestContext) {
  const response = await request.get(`${apiOrigin}/__mock/calls`)
  return (await response.json()) as { method: string; path: string; body: Record<string, unknown> }[]
}

test('a rule from a mail shows what it matches and creates a folder', async ({ page, request }) => {
  await page.goto('/en-US')
  await page.getByRole('link', { name: 'Invoice 42' }).click()
  await page.getByRole('button', { name: 'Always do this with mails like this one' }).click()
  const dialog = page.getByRole('dialog', { name: 'New rule' })
  await expect(dialog.getByLabel('Sender')).toHaveValue('jamie@example.com')
  await expect(dialog.getByLabel('Place in the order')).toHaveValue('first')
  await expect(dialog).toContainText('mails of the last 7 days match.')

  await dialog.getByLabel('Then').selectOption('move')
  await dialog.getByRole('button', { name: 'New folder' }).click()
  await dialog.getByLabel('Name of the new folder').fill('Bills')
  await dialog.getByLabel('Inside').selectOption('Archive')
  // Nothing is created while typing.
  expect((await calls(request)).filter((call) => call.path.endsWith('/folders'))).toEqual([])
  await dialog.getByRole('button', { name: 'Create folder' }).click()
  await expect(dialog.getByLabel('Folder', { exact: true })).toHaveValue('Archive/Bills')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Save rule' }).click()
  await expect(page.getByText('The rule is saved.')).toBeVisible()

  const sent = (await calls(request)).find((call) => call.path === '/v1/rules')
  expect(sent?.body).toMatchObject({
    sender: 'jamie@example.com',
    action: 'move',
    target_folder: 'Archive/Bills',
    place: 'first',
  })
})

test('rules are added, put in order, changed and deleted', async ({ page }) => {
  await page.goto('/en-US/rules')
  await expect(page.getByText('No rules yet')).toBeVisible()
  await expectAccessible(page)

  for (const subject of ['first', '<img src=x onerror="alert(1)">']) {
    await page.getByRole('button', { name: 'New rule' }).click()
    const dialog = page.getByRole('dialog', { name: 'New rule' })
    await dialog.getByRole('button', { name: 'Save rule' }).click()
    await expect(dialog.getByRole('alert')).toContainText('Fill in at least one condition.')
    await dialog.getByLabel('Subject contains').fill(subject)
    await dialog.getByRole('button', { name: 'Save rule' }).click()
    await expect(dialog).toBeHidden()
  }
  const rules = page.getByRole('list', { name: 'Your rules' }).getByRole('listitem')
  await expect(rules).toHaveCount(2)
  // A condition is text.
  await expect(rules.nth(1)).toContainText('<img src=x onerror="alert(1)">')
  await expect(rules.locator('img')).toHaveCount(0)

  await page.getByRole('button', { name: 'Move rule 2 up' }).click()
  await expect(rules.nth(1)).toContainText('first')
  await page.getByRole('button', { name: 'Edit rule 2' }).click()
  const dialog = page.getByRole('dialog', { name: 'Change rule' })
  await dialog.getByLabel('Subject contains').fill('second')
  await dialog.getByRole('button', { name: 'Save rule' }).click()
  await expect(rules.nth(1)).toContainText('second')
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Delete rule 1' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
  await expect(rules).toHaveCount(1)
})

test.describe('failures', () => {
  test.use({ allowStatuses: [401, 500] })

  test('suggestions that do not load are an error, not an empty list', async ({ page }) => {
    await page.route(`${apiOrigin}/v1/rule-suggestions`, (route) =>
      route.fulfill({
        status: 500,
        headers: {
          'Access-Control-Allow-Origin': process.env.E2E_APP_ORIGIN!,
          'Access-Control-Allow-Credentials': 'true',
        },
        json: { title: 'Failed', status: 500, code: 'internal' },
      }),
    )
    await page.goto('/en-US/rules')
    await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    await expect(page.getByText('No rules yet')).toBeHidden()
  })
})

test('the trash is no folder for a rule', async ({ page }) => {
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'New rule' }).click()
  const dialog = page.getByRole('dialog', { name: 'New rule' })
  await dialog.getByLabel('Sender').fill('jamie@example.com')
  await dialog.getByLabel('Mailbox').selectOption({ index: 1 })
  await dialog.getByLabel('Then').selectOption('move')
  const folder = dialog.getByLabel('Folder', { exact: true })
  await expect(folder.getByRole('option', { name: 'Invoices' })).toBeAttached()
  await expect(folder.getByRole('option', { name: 'Trash' })).toHaveCount(0)
  await dialog.getByRole('button', { name: 'New folder' }).click()
  await expect(dialog.getByLabel('Inside').getByRole('option', { name: 'Trash' })).toHaveCount(0)
})

for (const [button, message, left] of [
  ['Add rule', 'The rule is saved.', 1],
  ['Do not suggest again', 'This rule is not suggested again.', 0],
] as const) {
  test(`a suggested rule: ${button}`, async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/suggest`)
    await page.goto('/en-US/rules')
    await expect(page.getByText('You decided this way 5 times:')).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: button }).click()
    await expect(page.getByText(message)).toBeVisible()
    if (left === 0) await expect(page.getByText('No rules yet')).toBeVisible()
    else await expect(page.getByRole('list', { name: 'Your rules' }).getByRole('listitem')).toHaveCount(left)
  })
}

test('the GitHub rules are shown before they are added', async ({ page, request }) => {
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'Set up GitHub' }).click()
  const dialog = page.getByRole('dialog', { name: 'Rules for GitHub mail' })
  await dialog.getByLabel('Your own accounts').fill('acme, other')
  await dialog.getByLabel('Folder', { exact: true }).selectOption('Travel')
  await expect(dialog.getByRole('listitem')).toHaveCount(3)
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Add these rules' }).click()
  await expect(page.getByText('The rules are added.')).toBeVisible()
  const sent = (await calls(request)).filter((call) => call.path === '/v1/rules')
  expect(sent.map((call) => call.body.github_owner ?? call.body.github_kind)).toEqual([
    'acme',
    'other',
    'release',
  ])
})

test('more accounts than the GitHub rules take are named as the problem', async ({ page }) => {
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'Set up GitHub' }).click()
  const dialog = page.getByRole('dialog', { name: 'Rules for GitHub mail' })
  await dialog.getByLabel('Your own accounts').fill('a b c d e f g h i j k')
  await dialog.getByLabel('Folder', { exact: true }).selectOption('Travel')
  await dialog.getByRole('button', { name: 'Add these rules' }).click()
  await expect(dialog.getByRole('alert')).toContainText('Enter at most 10 account names.')
})

test('without moving, the GitHub rules say why they cannot be used', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/no-move`)
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'Set up GitHub' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('cannot move mail')
  await expect(dialog.getByRole('button', { name: 'Add these rules' })).toBeDisabled()
})

test('one click confirms a group with several lists', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/github`)
  await page.goto('/en-US')
  const info = page.getByRole('region', { name: /^Good to know/ })
  await expect(info.getByRole('link', { name: 'tofu 1.0 is out' })).toBeVisible()
  await expect(info.getByRole('link', { name: 'Decided by a rule' })).toBeVisible()
  const automatic = page.getByRole('region', { name: /^Automatic messages/ })
  for (const list of ownLists) {
    await expect(automatic.getByRole('button', { name: `Confirm all ${list}` })).toBeVisible()
  }
  await automatic.getByRole('button', { name: 'Confirm all Automatic messages' }).click()
  const dialog = page.getByRole('alertdialog', { name: 'Confirm 5 proposals?' })
  await expect(dialog).toContainText('4 messages move to their proposed folders.')
  await dialog.getByRole('button', { name: 'Confirm proposals' }).click()
  await expect(page.getByText('5 actions confirmed.')).toBeVisible()
  expect((await calls(request)).map((call) => call.path)).toEqual(['/v1/actions/confirm'])
})

for (const [locale, title, button] of [
  ['de-DE', 'Regeln', 'Neue Regel'],
  ['en-US', 'Rules', 'New rule'],
] as const) {
  test.describe('at 360 px', () => {
    test.use({ viewport: { width: 360, height: 800 } })

    test(`the rules and the dialog fit in ${locale}`, async ({ page, request }) => {
      await request.post(`${apiOrigin}/__mock/suggest`)
      await page.goto(`/${locale}/rules`)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(title)
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
      await page.getByRole('button', { name: button }).click()
      await expect(page.getByRole('dialog')).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
    })
  })
}

test('a rule of another mailbox keeps its folder when it is changed', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/two-mailboxes`)
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'Edit rule 1' }).click()
  const dialog = page.getByRole('dialog', { name: 'Change rule' })
  await expect(dialog.getByLabel('Folder', { exact: true })).toHaveValue('Travel')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('button', { name: 'Edit rule 2' }).click()
  await expect(dialog.getByLabel('Folder', { exact: true })).toHaveValue('Invoices')
})
