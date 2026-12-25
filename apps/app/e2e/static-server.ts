// SPDX-License-Identifier: Elastic-2.0

// Serves the static build for the browser tests, like static-server: it writes the base path into
// the files in place of the placeholder of the image, falls back to the app shell, and sends
// /config.json and a Content-Security-Policy that allows inline scripts only by their hash and no
// inline style. So a test fails on what the policy of the image would block.
import { createHash } from 'node:crypto'
import { createServer } from 'node:http'
import { readFile, stat } from 'node:fs/promises'
import { extname, join, normalize } from 'node:path'
import { fileURLToPath } from 'node:url'

const port = Number(process.env.E2E_APP_PORT ?? 4191)
const apiUrl = process.env.E2E_API_URL ?? 'http://127.0.0.1:8791'
const root = fileURLToPath(new URL('../.output/public', import.meta.url))

const types: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json',
  '.svg': 'image/svg+xml',
  '.ico': 'image/x-icon',
  '.png': 'image/png',
  '.txt': 'text/plain; charset=utf-8',
}

async function find(pathname: string): Promise<string | null> {
  const clean = normalize(decodeURIComponent(pathname)).replace(/^(\.\.[/\\])+/, '')
  for (const candidate of [join(root, clean), join(root, clean, 'index.html')]) {
    if (!candidate.startsWith(root)) continue
    try {
      if ((await stat(candidate)).isFile()) return candidate
    } catch {
      // Try the next candidate.
    }
  }
  return null
}

/** The policy of a page: the hashes of its inline scripts and the API as the only other origin. */
function policy(html: string): string {
  const hashes = [...html.matchAll(/<script(?![^>]*\ssrc=)([^>]*)>([\s\S]*?)<\/script>/g)]
    .filter((match) => !match[1]!.includes('application/'))
    .map((match) => `'sha256-${createHash('sha256').update(match[2]!).digest('base64')}'`)
  return [
    "default-src 'self'",
    `script-src 'self' ${hashes.join(' ')}`,
    "style-src 'self'",
    "img-src 'self' data:",
    `connect-src 'self' ${apiUrl}`,
    "frame-ancestors 'none'",
  ].join('; ')
}

createServer(async (request, response) => {
  const url = new URL(request.url ?? '/', `http://127.0.0.1:${port}`)
  if (url.pathname === '/config.json') {
    response.writeHead(200, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' })
    response.end(
      JSON.stringify({
        api_url: apiUrl,
        imprint_url: 'https://example.com/imprint',
        privacy_url: 'https://example.com/privacy',
      }),
    )
    return
  }
  const file = (await find(url.pathname)) ?? (extname(url.pathname) === '' ? join(root, '200.html') : null)
  if (!file) {
    response.writeHead(404).end()
    return
  }
  let content: Buffer | string = await readFile(file)
  // `task check:web-e2e` tests the build of the image, which has a placeholder as its base path.
  if (['.html', '.js', '.css', '.json'].includes(extname(file))) {
    content = content.toString().replaceAll('/__ss_base__/', '/')
  }
  response.writeHead(200, {
    'Content-Type': types[extname(file)] ?? 'application/octet-stream',
    ...(extname(file) === '.html' ? { 'Content-Security-Policy': policy(content.toString()) } : {}),
  })
  response.end(content)
}).listen(port, '127.0.0.1', () => {
  console.log(`Static app on http://127.0.0.1:${port}`)
})
