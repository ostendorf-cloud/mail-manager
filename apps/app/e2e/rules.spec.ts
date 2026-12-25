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

test('a rule is switched on after its preview, and off without a question', async ({ page, request }) => {
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'New rule' }).click()
  const form = page.getByRole('dialog', { name: 'New rule' })
  await form.getByLabel('Sender').fill('jamie@example.com')
  await form.getByLabel('Then').selectOption('archive')
  await form.getByLabel('Also mark the mail as read').check()
  await form.getByRole('button', { name: 'Save rule' }).click()

  const rule = page.getByRole('list', { name: 'Your rules' }).getByRole('listitem')
  await expect(rule).toContainText('Archive, also mark as read')
  const toggle = page.getByRole('switch', { name: 'Act by itself, rule 1' })
  await expect(toggle).not.toBeChecked()
  await toggle.click()
  const dialog = page.getByRole('dialog', { name: 'Let this rule act by itself?' })
  await expect(dialog).toContainText('A forged mail can match the rule too.')
  await expect(dialog.getByRole('list', { name: 'Mails of the last 7 days' })).toContainText('Invoice 42')
  await expectAccessible(page)
  // Nothing is switched on before the click.
  expect((await calls(request)).filter((call) => call.path.endsWith('/switch-on'))).toEqual([])
  await dialog.getByRole('button', { name: 'Switch on' }).click()
  await expect(toggle).toBeChecked()
  await expect(rule).toContainText('changes without a click.')
  await expectAccessible(page)

  await toggle.click()
  await expect(toggle).not.toBeChecked()
  const sent = await calls(request)
  expect(sent.find((call) => call.path === '/v1/rules')?.body).toMatchObject({ also_mark_read: true })
})

for (const [button, switched] of [
  ['Carry out and go on', true],
  ['Switch off', false],
] as const) {
  test(`a held rule: ${button}`, async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/held`)
    await page.goto('/en-US/rules')
    await expect(page.getByText('1,200 mails matched at once.')).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: button }).click()
    await expect(page.getByText('matched at once')).toBeHidden()
    const toggle = page.getByRole('switch', { name: 'Act by itself, rule 1' })
    await expect(toggle).toBeChecked({ checked: switched })
  })
}

test('a rule is applied to the inbox from the count to the undo', async ({ page, request }) => {
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'New rule' }).click()
  const form = page.getByRole('dialog', { name: 'New rule' })
  await form.getByLabel('Mailbox').selectOption({ index: 1 })
  await form.getByLabel('Sender').fill('jamie@example.com')
  await form.getByLabel('Then').selectOption('move')
  await form.getByLabel('Folder', { exact: true }).selectOption('Travel')
  await form.getByRole('button', { name: 'Save rule' }).click()

  await page.getByRole('button', { name: 'Apply to the inbox, rule 1' }).click()
  const dialog = page.getByRole('dialog', { name: 'Apply this rule to the inbox' })
  await dialog.getByRole('button', { name: 'Count mails' }).click()
  await expect(dialog.getByText('Change 3 mails?')).toBeVisible()
  await expect(dialog).toContainText('An old invoice')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Change 3 mails' }).click()

  const run = page.getByRole('region', { name: /^Last run in/ })
  await expect(run).toContainText('3 of 3 mails done')
  await expectAccessible(page)
  await run.getByRole('button', { name: /^Undo the run/ }).click()
  await expect(run).toContainText('Undone: 3 mails are back.')
  // A confirmed run is not stopped when its dialog closes.
  expect((await calls(request)).filter((call) => call.path.endsWith('/stop'))).toEqual([])
})

test('a count that is not confirmed is deleted when the dialog closes', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/held`)
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'Apply to the inbox, rule 1' }).click()
  const dialog = page.getByRole('dialog', { name: 'Apply this rule to the inbox' })
  await dialog.getByRole('button', { name: 'Count mails' }).click()
  await expect(dialog.getByText('Change 3 mails?')).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect
    .poll(async () => (await calls(request)).filter((call) => call.path.endsWith('/stop')).length)
    .toBe(1)
})

// The count signs in to the mail server, so it can take longer than the person waits.
test('a count that answers after its dialog closed is stopped and belongs to no other rule', async ({
  page,
  request,
}) => {
  await request.post(`${apiOrigin}/__mock/held`)
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'New rule' }).click()
  const form = page.getByRole('dialog', { name: 'New rule' })
  await form.getByLabel('Mailbox').selectOption({ index: 1 })
  await form.getByLabel('Subject contains').fill('invoice')
  await form.getByLabel('Then').selectOption('archive')
  await form.getByRole('button', { name: 'Save rule' }).click()
  await expect(form).toBeHidden()

  const answer = Promise.withResolvers<undefined>()
  await page.route('**/v1/rules/*/runs', async (route) => {
    const response = await route.fetch()
    await answer.promise
    await route.fulfill({ response })
  })
  const dialog = page.getByRole('dialog', { name: 'Apply this rule to the inbox' })
  await page.getByRole('button', { name: 'Apply to the inbox, rule 1' }).click()
  await dialog.getByRole('button', { name: 'Count mails' }).click()
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await page.getByRole('button', { name: 'Apply to the inbox, rule 2' }).click()
  answer.resolve(undefined)
  await expect
    .poll(async () => (await calls(request)).filter((call) => call.path.endsWith('/stop')).length)
    .toBe(1)
  await expect(dialog.getByRole('button', { name: 'Count mails' })).toBeEnabled()
  await expect(dialog.getByText('Change 3 mails?')).toBeHidden()
})

test('a run that stopped in its first batch can be undone', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/begun`)
  await page.goto('/en-US/rules')
  const run = page.getByRole('region', { name: /^Last run in/ })
  await expect(run).toContainText('0 of 5 mails done')
  await run.getByRole('button', { name: /^Undo the run/ }).click()
  await expect(run).toContainText('Undone: 5 mails are back.')
})

test('what a rule did is undone for one mail and for all', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/filed`)
  await page.goto('/en-US')
  const done = page.getByRole('region', { name: 'Done by your rules' })
  await expect(done).toContainText('2 mails done')
  await done.getByRole('button', { name: 'Show mails Rule 1' }).click()
  await expect(done.getByText('Done by a rule')).toHaveCount(2)
  await expectAccessible(page)

  await done.getByRole('button', { name: 'Undo for Filed mail 1' }).click()
  await expect(page.getByText('1 mail is being put back.')).toBeVisible()
  await expect(done.getByText('Undone', { exact: true })).toHaveCount(1)

  await done.getByRole('button', { name: 'Undo all Rule 1' }).click()
  const dialog = page.getByRole('alertdialog', { name: 'Undo 1 action of a rule?' })
  await dialog.getByRole('button', { name: 'Undo all' }).click()
  await expect(done.getByText('Undone', { exact: true })).toHaveCount(2)
  await expect(done.getByRole('button', { name: 'Undo all Rule 1' })).toBeHidden()
})

test.describe('automatic rules at 360 px', () => {
  test.use({ viewport: { width: 360, height: 800 } })

  for (const locale of ['de-DE', 'en-US']) {
    test(`they fit in ${locale}`, async ({ page, request }) => {
      await request.post(`${apiOrigin}/__mock/filed`)
      await page.goto(`/${locale}`)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      await page
        .getByRole('button', { name: /Rule 1$|Regel 1$/ })
        .first()
        .click()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
      await page.goto(`/${locale}/rules`)
      await expect(page.getByRole('switch')).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
      await page.getByRole('switch').click()
      await expect(page.getByRole('switch')).not.toBeChecked()
      await page.getByRole('switch').click()
      await expect(page.getByRole('dialog')).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
    })
  }
})
