// SPDX-License-Identifier: Elastic-2.0

import type { APIRequestContext, Page } from '@playwright/test'
import { apiOrigin, expect, expectAccessible, expectNoSidewaysScroll, signIn, test } from './fixtures.ts'

// Chromium under test reaches no push service, so the subscription of the browser is replaced. It is
// kept in localStorage, so it outlives a reload like a real one. Headless Chromium also refuses every
// permission to notify, so the question is replaced too.
const stored = 'test-push-endpoint'

/** Makes the question about notifications answer like this. */
function answerPermission(page: Page, answer: NotificationPermission) {
  return page.addInitScript((given) => {
    let permission: NotificationPermission = 'default'
    Object.defineProperty(Notification, 'permission', { configurable: true, get: () => permission })
    Notification.requestPermission = async () => (permission = given)
  }, answer)
}

test.beforeEach(async ({ context, page, request }) => {
  await signIn(context)
  await answerPermission(page, 'granted')
  await request.post(`${apiOrigin}/__mock/push`)
  await page.addInitScript((key) => {
    const subscription = (endpoint: string) =>
      ({
        endpoint,
        unsubscribe: async () => {
          localStorage.removeItem(key)
          return true
        },
        toJSON: () => ({ endpoint, keys: { p256dh: 'BPk', auth: 'c2VjcmV0' } }),
      }) as unknown as PushSubscription
    PushManager.prototype.getSubscription = async () => {
      const endpoint = localStorage.getItem(key)
      return endpoint ? subscription(endpoint) : null
    }
    PushManager.prototype.subscribe = async () => {
      localStorage.setItem(key, 'https://push.example.com/send/this')
      return subscription('https://push.example.com/send/this')
    }
  }, stored)
})

async function calls(request: APIRequestContext) {
  const response = await request.get(`${apiOrigin}/__mock/calls`)
  return (await response.json()) as { method: string; path: string; body: Record<string, unknown> }[]
}

const subscribed = (page: Page) => page.evaluate((key) => localStorage.getItem(key), stored)

test('this browser is switched on and off, and another one is removed', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/other-browser`)
  await page.goto('/en-US/settings')
  const toggle = page.getByRole('switch', { name: 'Notifications in this browser' })
  await expect(toggle).not.toBeChecked()
  await expect(page.getByText('Off. This browser gets no notifications.')).toBeVisible()
  await expectAccessible(page)

  await toggle.click()
  await expect(toggle).toBeChecked()
  await expect(page.getByText('This browser', { exact: true })).toBeVisible()
  await expectAccessible(page)
  const sent = (await calls(request)).find((call) => call.path === '/v1/push-subscriptions')
  expect(sent?.body).toMatchObject({ endpoint: 'https://push.example.com/send/this', auth: 'c2VjcmV0' })
  expect(sent?.body.label).toContain('Chrome')

  await page.getByRole('button', { name: 'Remove Safari, iPhone' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Remove' }).click()
  await expect(page.getByRole('main')).not.toContainText('Safari, iPhone')
  await expect(toggle).toBeChecked()

  await toggle.click()
  await expect(toggle).not.toBeChecked()
  await expect(page.getByText('No browser gets notifications yet.')).toBeVisible()
  expect(await subscribed(page)).toBeNull()

  await page.setViewportSize({ width: 360, height: 800 })
  await expectNoSidewaysScroll(page)
})

test('a refused permission keeps the browser off', async ({ page, request }) => {
  await answerPermission(page, 'denied')
  await page.goto('/en-US/settings')
  const toggle = page.getByRole('switch', { name: 'Notifications in this browser' })
  await toggle.click()
  await expect(page.getByText('Blocked. Allow notifications for this page')).toBeVisible()
  await expect(toggle).toBeDisabled()
  expect((await calls(request)).filter((call) => call.path === '/v1/push-subscriptions')).toEqual([])
})

test('signing out removes the entry of this browser before the logout', async ({ page, request }) => {
  await page.goto('/en-US/settings')
  const toggle = page.getByRole('switch', { name: 'Notifications in this browser' })
  await toggle.click()
  await expect(toggle).toBeChecked()

  await page.getByRole('button', { name: 'Alex Example' }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/sign-in$/)
  const made = (await calls(request)).map((call) => `${call.method} ${call.path}`)
  const deleted = made.findIndex((call) => call.startsWith('DELETE /v1/push-subscriptions/'))
  expect(deleted).toBeGreaterThan(-1)
  expect(made.indexOf('POST /v1/auth/logout')).toBeGreaterThan(deleted)
  expect(await subscribed(page)).toBeNull()
})

test('the subscription of another person ends', async ({ page }) => {
  await page.goto('/en-US/settings')
  await page.evaluate(async (key) => {
    await navigator.serviceWorker.register('/sw.js')
    await navigator.serviceWorker.ready
    localStorage.setItem(key, 'https://push.example.com/send/of-someone-else')
  }, stored)
  await page.reload()
  await expect.poll(() => subscribed(page)).toBeNull()
})

test('the rule dialog offers the switch only for keep', async ({ page, request }) => {
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'New rule' }).click()
  const dialog = page.getByRole('dialog', { name: 'New rule' })
  const toggle = dialog.getByRole('switch', { name: 'Notify me' })
  await expect(toggle).not.toBeChecked()
  await dialog.getByLabel('Then').selectOption('archive')
  await expect(toggle).toBeHidden()
  await dialog.getByLabel('Then').selectOption('keep')
  await dialog.getByLabel('Subject contains').fill('Release')
  await toggle.click()
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Save rule' }).click()
  await expect(page.getByRole('list', { name: 'Your rules' })).toContainText('Notify me')
  const sent = (await calls(request)).find((call) => call.path === '/v1/rules')
  expect(sent?.body).toMatchObject({ action: 'keep', notify: true })
})

test('without a key there is no card and no switch', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/reset`)
  await page.goto('/en-US/settings')
  await expect(page.getByRole('heading', { name: 'Delete account' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Notifications' })).toHaveCount(0)
  await page.goto('/en-US/rules')
  await page.getByRole('button', { name: 'New rule' }).click()
  await expect(page.getByRole('dialog', { name: 'New rule' }).getByLabel('Then')).toBeVisible()
  await expect(page.getByRole('switch')).toHaveCount(0)
})
