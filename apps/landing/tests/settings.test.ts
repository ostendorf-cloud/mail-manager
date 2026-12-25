// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { docsLink, normalizeUrl, pageUrl, readSettings, variables } from '../shared/settings'

describe('readSettings', () => {
  it('has public addresses as defaults and no app or legal address', () => {
    const settings = readSettings({})
    for (const address of [settings.siteUrl, settings.docsUrl, settings.repositoryUrl]) {
      expect(address).toMatch(/^https:\/\/[^/]+(\/[^/]+)*$/)
    }
    expect(settings).toMatchObject({ appUrl: '', imprintUrl: '', privacyUrl: '', basePath: '' })
  })

  it('takes every address from its variable and drops a trailing slash', () => {
    const settings = readSettings({
      [variables.siteUrl]: 'https://example.com/',
      [variables.docsUrl]: 'https://docs.example.com',
      [variables.repositoryUrl]: 'https://git.example.com/org/repo///',
    })
    expect(settings).toMatchObject({
      siteUrl: 'https://example.com',
      docsUrl: 'https://docs.example.com',
      repositoryUrl: 'https://git.example.com/org/repo',
    })
  })

  it('takes the app and the legal addresses, which may stay empty', () => {
    const env = {
      [variables.appUrl]: 'https://app.example.com/',
      [variables.imprintUrl]: 'https://example.com/imprint',
      [variables.privacyUrl]: 'https://example.com/privacy',
    }
    expect(readSettings(env)).toMatchObject({
      appUrl: 'https://app.example.com',
      imprintUrl: 'https://example.com/imprint',
      privacyUrl: 'https://example.com/privacy',
    })
    expect(readSettings({ [variables.appUrl]: ' ' }).appUrl).toBe('')
    expect(() => readSettings({ [variables.appUrl]: 'app.example.com' })).toThrow(/APP_URL/)
  })

  it('has one variable for each setting and takes the base path as it is', () => {
    expect(variables).toEqual({
      siteUrl: 'SITE_URL',
      docsUrl: 'DOCS_URL',
      repositoryUrl: 'REPOSITORY_URL',
      appUrl: 'APP_URL',
      imprintUrl: 'IMPRINT_URL',
      privacyUrl: 'PRIVACY_URL',
      basePath: 'BASE_PATH',
    })
    expect(readSettings({ [variables.basePath]: '/site' }).basePath).toBe('/site')
  })

  it('treats an empty variable as unset', () => {
    expect(readSettings({ [variables.docsUrl]: '  ' }).docsUrl).toBe(readSettings({}).docsUrl)
  })

  it('refuses a value that is no http address and names the variable', () => {
    expect(() => readSettings({ [variables.docsUrl]: 'docs.example.com' })).toThrow(/DOCS_URL/)
    expect(() => readSettings({ [variables.repositoryUrl]: 'ftp://example.com' })).toThrow(/http/)
  })
})

describe('normalizeUrl', () => {
  it('refuses a query and a fragment', () => {
    expect(() => normalizeUrl('X', 'https://example.com/?a=1')).toThrow(/query/)
    expect(() => normalizeUrl('X', 'https://example.com/#a')).toThrow(/fragment/)
  })
})

describe('docsLink', () => {
  it('has no link without a documentation address', () => {
    expect(docsLink({ ...readSettings({}), docsUrl: '' }, 'en-US')).toBeNull()
  })

  const settings = readSettings({ [variables.docsUrl]: 'https://docs.example.com' })

  it('points English to the root of the documentation', () => {
    expect(docsLink(settings, 'en-US', '/getting-started')).toBe('https://docs.example.com/getting-started')
    expect(docsLink(settings, 'en-US')).toBe('https://docs.example.com')
  })

  it('points German below /de-DE', () => {
    expect(docsLink(settings, 'de-DE', '/getting-started')).toBe(
      'https://docs.example.com/de-DE/getting-started',
    )
  })
})

describe('pageUrl', () => {
  it('puts the locale into the address of the page', () => {
    expect(pageUrl(readSettings({ [variables.siteUrl]: 'https://example.com' }), 'de-DE')).toBe(
      'https://example.com/de-DE/',
    )
  })
})
