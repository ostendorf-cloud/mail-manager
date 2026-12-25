// SPDX-License-Identifier: Elastic-2.0

// Writes the screenshots of the day page for the landing page, from the built web app against the
// mock API with the invented day of example-day.ts. Run `task build:web` first, then in apps/app:
// `node e2e/screenshot.ts`.
import { spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { chromium, type Browser } from '@playwright/test'

const app = 'http://127.0.0.1:4191'
const api = 'http://127.0.0.1:8791'
const here = (path: string) => fileURLToPath(new URL(path, import.meta.url))

const servers = ['mock-api.ts', 'static-server.ts'].map((file) =>
  spawn(process.execPath, [here(file)], { stdio: 'ignore' }),
)

async function ready(url: string) {
  for (let attempt = 0; attempt < 50; attempt++) {
    try {
      if ((await fetch(url)).ok) return
    } catch {
      // The server is not up yet.
    }
    await new Promise((resolve) => setTimeout(resolve, 100))
  }
  throw new Error(`${url} does not answer`)
}

async function shoot(
  browser: Browser,
  locale: string,
  mode: 'light' | 'dark',
  size: { width: number; height: number; scale: number },
  file: string,
) {
  const context = await browser.newContext({
    locale,
    colorScheme: mode,
    viewport: { width: size.width, height: size.height },
    deviceScaleFactor: size.scale,
    reducedMotion: 'reduce',
  })
  await context.addCookies([{ name: 'mock_session', value: '1', url: api }])
  const page = await context.newPage()
  await page.goto(`${app}/${locale}`)
  await page.getByRole('heading', { level: 2 }).first().waitFor()
  await page.waitForLoadState('load')
  await page.waitForTimeout(500)
  await page.screenshot({ path: here(`../../landing/public/${file}.png`) })
  await context.close()
}

try {
  await ready(`${api}/health`)
  await ready(`${app}/config.json`)
  const browser = await chromium.launch()
  for (const locale of ['en-US', 'de-DE']) {
    await fetch(`${api}/__mock/example?locale=${locale}`, { method: 'POST' })
    for (const mode of ['light', 'dark'] as const) {
      await shoot(browser, locale, mode, { width: 1280, height: 800, scale: 1.5 }, `day-${locale}-${mode}`)
    }
    // The picture of a link preview.
    await shoot(browser, locale, 'light', { width: 1200, height: 630, scale: 1 }, `og-${locale}`)
  }
  await browser.close()
} finally {
  for (const server of servers) server.kill()
}
