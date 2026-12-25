// SPDX-License-Identifier: Elastic-2.0

import { execFileSync } from 'node:child_process'
import { defineConfig, devices } from '@playwright/test'

/** A port nothing listens on. The config is read again in each worker, which takes it from the env. */
function port(name: 'E2E_APP_PORT' | 'E2E_API_PORT'): string {
  process.env[name] ??= execFileSync(process.execPath, [
    '-e',
    "const s=require('net').createServer().listen(0,'127.0.0.1',()=>{console.log(s.address().port);s.close()})",
  ])
    .toString()
    .trim()
  return process.env[name]
}

const app = `http://127.0.0.1:${port('E2E_APP_PORT')}`
const api = `http://127.0.0.1:${port('E2E_API_PORT')}`
process.env.E2E_APP_ORIGIN = app
process.env.E2E_API_URL = api

// The suite runs the static build against a small mock API. `task check:web-e2e` builds first.
export default defineConfig({
  testDir: 'e2e',
  testMatch: '**/*.spec.ts',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list']],
  use: {
    baseURL: app,
    locale: 'en-US',
    trace: 'off',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: [
    { command: 'node e2e/mock-api.ts', url: `${api}/health`, reuseExistingServer: false },
    { command: 'node e2e/static-server.ts', url: `${app}/config.json`, reuseExistingServer: false },
  ],
})
