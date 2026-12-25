// SPDX-License-Identifier: Elastic-2.0

import type { APIRequestContext, Page } from '@playwright/test'
import { htmlSubject, htmlSummary, longList, shortList, today } from './data.ts'
import { apiOrigin, expect, expectAccessible, expectNoSidewaysScroll, signIn, test } from './fixtures.ts'

test.beforeEach(async ({ context }) => {
  await signIn(context)
})

async function calls(request: APIRequestContext) {
  const response = await request.get(`${apiOrigin}/__mock/calls`)
  return (await response.json()) as { path: string; body: { ids?: string[]; message_ids?: string[] } }[]
}

const group = (page: Page, name: string | RegExp) => page.getByRole('region', { name })

// The button that opens a list, not the one that archives it. No pattern is built from a list name:
// CodeQL reads it as a host whose dots match any character.
const listButton = (within: ReturnType<typeof group>, list: string) =>
  within.locator('button[aria-expanded]').filter({ hasText: list })

test('the start opens today with the groups in their order', async ({ page }) => {
  await page.goto('/en-US')
  await expect(page).toHaveURL(new RegExp(`/en-US/days/${today()}$`))
  await expect(page.getByRole('heading', { level: 2 })).toHaveText([
    /^Needs you\s*2$/,
    /^Good to know\s*4$/,
    /^Newsletters and advertising\s*130$/,
    /^Automatic messages\s*234$/,
    /^Not summarized\s*1$/,
  ])
  await expect(page.getByText('Summaries come from a model and can be wrong.')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Day before' })).toBeVisible()
  await expect(
    page.getByRole('contentinfo').or(page.getByRole('navigation', { name: 'Legal' })),
  ).toBeVisible()
  const info = group(page, /^Good to know/)
  await expect(info).toContainText('This mail server cannot move mail.')
  await expect(info).toContainText('(done)')
  await expect(info).toContainText('(obsolete, the mail has changed)')
  await expect(info).toContainText('(confirmed, not done yet)')
  await expectAccessible(page)
})

test('HTML in a subject and in a summary appears as text, and addresses are no links', async ({ page }) => {
  await page.goto('/en-US')
  const needsYou = group(page, /^Needs you/)
  await expect(needsYou.getByRole('link', { name: htmlSubject })).toBeVisible()
  // The server never proposes anything for this group, so it offers no "Confirm all".
  await expect(needsYou.getByRole('button', { name: /^Confirm all/ })).toHaveCount(0)
  await expect(needsYou.getByText(htmlSummary)).toBeVisible()
  await expect(needsYou.locator('img, b')).toHaveCount(0)
  await expect(needsYou.locator('a[href*="evil"], a[href^="mailto:"]')).toHaveCount(0)

  await needsYou.getByRole('link', { name: htmlSubject }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(htmlSubject)
  await page.getByRole('button', { name: 'Show mail' }).click()
  await expect(page.getByRole('main')).toContainText('<script>alert(1)</script>')
  await expect(page.getByRole('main').locator('a[href*="evil"]')).toHaveCount(0)
  await expect(page.getByText('The mail is longer.')).toBeVisible()
  await expectAccessible(page)
})

test('a proposal is confirmed and another one dismissed', async ({ page, request }) => {
  await page.goto('/en-US')
  await page.getByRole('button', { name: 'Confirm the proposal for Invoice 42' }).click()
  const needsYou = group(page, /^Needs you/)
  await expect(needsYou).toContainText('Move to Invoices (confirmed, not done yet)')
  await page.getByRole('button', { name: `Dismiss the proposal for ${htmlSubject}` }).click()
  await expect(needsYou).toContainText('Archive (dismissed)')
  expect((await calls(request)).map((call) => call.path)).toEqual([
    '/v1/actions/confirm',
    '/v1/actions/dismiss',
  ])
})

test('confirming a group walks every page and sends batches of 100', async ({ page, request }) => {
  await page.goto('/en-US')
  const news = group(page, /^Newsletters/)
  await expect(news.getByRole('listitem')).toHaveCount(50)
  await news.getByRole('button', { name: 'Load more' }).click()
  await expect(news.getByRole('listitem')).toHaveCount(100)

  await news.getByRole('button', { name: 'Confirm all' }).click()
  const dialog = page.getByRole('alertdialog', { name: 'Confirm 130 proposals?' })
  await expect(dialog).toContainText('65 messages move to the archive folder.')
  await expect(dialog).toContainText('65 messages are marked as read in your mailbox.')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Confirm proposals' }).click()
  await expect(page.getByText('130 actions confirmed.')).toBeVisible()
  const sent = await calls(request)
  expect(sent.map((call) => call.body.ids?.length)).toEqual([100, 30])
})

test('a mailing list is collapsed, loads on request and is archived as a whole', async ({
  page,
  request,
}) => {
  const asked: string[] = []
  page.on('request', (sent) => asked.push(sent.url()))
  await page.goto('/en-US')
  const automatic = group(page, /^Automatic messages/)
  await expect(automatic.getByText('Backup finished')).toBeVisible()
  const list = listButton(automatic, longList)
  await expect(list).toContainText('230 messages, 230 unread')
  await expect(list).toHaveAttribute('aria-expanded', 'false')
  expect(asked.filter((url) => url.includes('list_id'))).toEqual([])

  await list.click()
  await expect(automatic.getByRole('link', { name: 'Run 1 failed' })).toBeVisible()
  await expect(automatic.getByRole('list', { name: longList }).getByRole('listitem')).toHaveCount(50)
  await expect(page).toHaveURL((url) => url.searchParams.get('list') === longList)
  await page.reload()
  await expect(automatic.getByRole('list', { name: longList })).toBeVisible()

  await automatic.getByRole('button', { name: `Archive all ${longList}` }).click()
  const dialog = page.getByRole('alertdialog', { name: 'Archive 230 messages?' })
  await expect(dialog).toContainText('230 messages move to the archive folder.')
  await dialog.getByRole('button', { name: 'Archive messages' }).click()
  await expect(page.getByText('230 actions confirmed.')).toBeVisible()

  await automatic.getByRole('button', { name: `Mark all as read ${shortList}` }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Mark as read' }).click()
  await expect(page.getByText('3 actions confirmed.')).toBeVisible()
  const sent = await calls(request)
  expect(sent.map((call) => call.body.message_ids?.length)).toEqual([100, 100, 30, 3])
})

test('a new message arrives through the event stream', async ({ page, request }) => {
  await page.goto('/en-US')
  await expect(group(page, /^Needs you/).getByRole('listitem')).toHaveCount(2)
  await request.post(`${apiOrigin}/__mock/arrive`)
  await expect(page.getByRole('link', { name: 'Just arrived' })).toBeVisible()
})

test.describe('a mail that is gone', () => {
  test.use({ allowStatuses: [401, 409] })

  test('the message page offers own actions, and a gone mail is explained', async ({ page, request }) => {
    await page.goto('/en-US')
    await page.getByRole('link', { name: 'Invoice 42' }).click()
    await page.getByRole('combobox', { name: 'Folder' }).selectOption('Travel')
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Move message' }).click()
    await expect(page.getByRole('main')).toContainText('Move to Travel (confirmed, not done yet)')
    expect((await calls(request))[0]!.body).toEqual({ kind: 'move', target_folder: 'Travel' })
    await page.getByRole('link', { name: 'Back to the day' }).click()

    await page.getByRole('link', { name: 'Your parcel arrived' }).click()
    await page.getByRole('button', { name: 'Show mail' }).click()
    await expect(page.getByRole('alert')).toContainText('This mail is no longer in the inbox.')
  })
})

test('without moving, a message can only be marked as read', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/no-move`)
  await page.goto('/en-US')
  await page.getByRole('link', { name: 'Invoice 42' }).click()
  await expect(page.getByRole('button', { name: 'Mark as read' })).toBeVisible()
  await expect(page.getByText('This mail server cannot move mail')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Archive message' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Move message' })).toHaveCount(0)
})

test('a day without mail says so and links back to the next one', async ({ page }) => {
  await page.goto('/en-US/days/2020-03-01')
  await expect(page.getByText('No mail on this day')).toBeVisible()
  await page.getByRole('link', { name: 'Day after' }).click()
  await expect(page).toHaveURL(/\/days\/2020-03-02$/)
})

test.describe('failures', () => {
  test.use({ allowStatuses: [401, 500] })

  test('a page that does not load keeps the messages and can be asked again', async ({ page }) => {
    await page.goto('/en-US')
    const news = group(page, /^Newsletters/)
    await expect(news.getByRole('listitem')).toHaveCount(50)
    await page.route(`${apiOrigin}/v1/messages?*`, (route) =>
      route.fulfill({
        status: 500,
        headers: {
          'Access-Control-Allow-Origin': process.env.E2E_APP_ORIGIN!,
          'Access-Control-Allow-Credentials': 'true',
        },
        json: { title: 'Failed', status: 500, code: 'internal' },
      }),
    )
    await news.getByRole('button', { name: 'Load more' }).click()
    await expect(news.getByRole('alert')).toContainText('The API reports an error.')
    await expect(news.getByRole('listitem')).toHaveCount(50)
    await page.unroute(`${apiOrigin}/v1/messages?*`)
    await news.getByRole('button', { name: 'Load more' }).click()
    await expect(news.getByRole('listitem')).toHaveCount(100)
    await expect(news.getByRole('alert')).toHaveCount(0)
  })

  test('a day that does not load offers a retry', async ({ page }) => {
    await page.route(`${apiOrigin}/v1/days/*`, (route) =>
      route.fulfill({
        status: 500,
        headers: {
          'Access-Control-Allow-Origin': process.env.E2E_APP_ORIGIN!,
          'Access-Control-Allow-Credentials': 'true',
        },
        json: { title: 'Failed', status: 500, code: 'internal' },
      }),
    )
    await page.goto('/en-US')
    await expect(page.getByRole('alert')).toContainText('The API reports an error.')
    await page.unroute(`${apiOrigin}/v1/days/*`)
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('heading', { level: 2 }).first()).toBeVisible()
  })
})

test.describe('at 360 px, in German and English', () => {
  test.use({ viewport: { width: 360, height: 740 } })

  for (const [locale, needsYou, mailboxes] of [
    ['de-DE', /^Braucht dich/, 'Postfächer'],
    ['en-US', /^Needs you/, 'Mailboxes'],
  ] as const) {
    test(`the day, a message, the mailboxes and the settings fit in ${locale}`, async ({ page }) => {
      await page.goto(`/${locale}`)
      await expect(group(page, needsYou)).toBeVisible()
      await listButton(group(page, /^(Automatische Nachrichten|Automatic messages)/), longList).click()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
      await page.getByRole('link', { name: 'Invoice 42' }).click()
      await expect(page.getByRole('heading', { level: 1 })).toHaveText('Invoice 42')
      await expect(page.getByRole('combobox')).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
      await page.goto(`/${locale}/mailboxes`)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(mailboxes)
      await expect(page.getByRole('heading', { level: 2, name: 'Private' })).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
      await page.goto(`/${locale}/settings`)
      await expect(page.getByRole('combobox')).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
    })
  }
})
