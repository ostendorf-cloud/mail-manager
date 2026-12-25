// SPDX-License-Identifier: Elastic-2.0

/** Settings that differ per deployment. They load at start from `/config.json`. */
export interface RuntimeSettings {
  /** Address of the API, for example `https://api.example.com`. No trailing slash. */
  api_url: string
  /** The legal pages of the operator. Null shows no link. */
  imprint_url: string | null
  privacy_url: string | null
}

export class SettingsError extends Error {
  constructor(message: string) {
    super(message)
    this.name = 'SettingsError'
  }
}

function webUrl(value: unknown, name: string): URL {
  let url: URL
  try {
    url = new URL(String(value))
  } catch {
    throw new SettingsError(`${name} in config.json is not a valid URL`)
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') {
    throw new SettingsError(`${name} in config.json must start with http or https`)
  }
  return url
}

/** Checks the parsed content of `config.json` and returns the settings. */
export function parseSettings(value: unknown): RuntimeSettings {
  if (typeof value !== 'object' || value === null) {
    throw new SettingsError('config.json must be a JSON object')
  }
  const fields = value as Record<string, unknown>
  if (typeof fields.api_url !== 'string' || fields.api_url.trim() === '') {
    throw new SettingsError('config.json needs the field api_url')
  }
  const api = webUrl(fields.api_url, 'api_url')
  const optional = (name: string) => {
    const field = fields[name]
    return field === undefined || field === null || field === '' ? null : webUrl(field, name).href
  }
  return {
    api_url: api.origin + api.pathname.replace(/\/+$/, ''),
    imprint_url: optional('imprint_url'),
    privacy_url: optional('privacy_url'),
  }
}

/**
 * Loads and checks `config.json`, which lives at the root of the app. `base` is the base path of the
 * app with a trailing slash. The browser must not serve the file from a cache.
 */
export async function loadSettings(fetchImpl: typeof fetch = fetch, base = '/'): Promise<RuntimeSettings> {
  const response = await fetchImpl(`${base}config.json`, { cache: 'no-store' })
  if (!response.ok) {
    throw new SettingsError(`config.json answered with status ${response.status}`)
  }
  return parseSettings(await response.json())
}
