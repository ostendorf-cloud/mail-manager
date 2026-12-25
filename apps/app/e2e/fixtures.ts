// SPDX-License-Identifier: Elastic-2.0

import AxeBuilder from '@axe-core/playwright'
import { expect, test as base, type BrowserContext, type Page } from '@playwright/test'

export const apiOrigin = process.env.E2E_API_URL!

export function signIn(context: BrowserContext) {
  return context.addCookies([{ name: 'mock_session', value: '1', url: apiOrigin }])
}

// Every test starts from the same data, and fails on a console error or an error of the page. A
// violation of the Content-Security-Policy is a console error too.
export const test = base.extend<{ allowStatuses: number[] }>({
  // The session call of a person who is not signed in answers 401. That is the normal case.
  allowStatuses: [[401], { option: true }],
  page: async ({ page, request, allowStatuses }, use) => {
    await request.post(`${apiOrigin}/__mock/reset`)
    const problems: string[] = []
    page.on('console', (message) => {
      if (message.type() !== 'error') return
      if (allowStatuses.some((status) => message.text().includes(`status of ${status}`))) return
      problems.push(message.text())
    })
    page.on('pageerror', (error) => problems.push(error.message))
    await use(page)
    expect(problems).toEqual([])
  },
})

export { expect }

/** The view has no finding of axe, in light and in dark. */
export async function expectAccessible(page: Page) {
  for (const mode of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: mode, reducedMotion: 'reduce' })
    await expect(page.locator('html')).toHaveClass(mode === 'dark' ? /dark/ : /^((?!dark).)*$/)
    // A color that is half way through a transition is no color to measure.
    await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== 'running'))
    const result = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'])
      .analyze()
    expect(result.violations, `axe findings in ${mode} mode`).toEqual([])
  }
}

/** The page does not scroll sideways. */
export async function expectNoSidewaysScroll(page: Page) {
  const width = await page.evaluate(() => document.documentElement.scrollWidth)
  expect(width).toBeLessThanOrEqual(page.viewportSize()!.width)
}
