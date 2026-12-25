// SPDX-License-Identifier: Elastic-2.0

// Serves the build of the image for the browser tests, like static-server: it writes addresses into
// the files in place of the placeholders of build/landing/build.env, and it sends a
// Content-Security-Policy that allows inline scripts only by their hash.
import { createHash } from 'node:crypto'
import { createServer } from 'node:http'
import { readFile, stat } from 'node:fs/promises'
import { extname, join, normalize } from 'node:path'
import { fileURLToPath } from 'node:url'

const port = Number(process.env.E2E_LANDING_PORT)
const root = fileURLToPath(new URL('../.output/public', import.meta.url))

// A second server of the suite runs without the app and the legal addresses, as a container does
// that has none set.
const bare = process.env.E2E_LANDING_BARE === '1'

// The longer placeholder first: it holds the shorter one.
const settings: [string, string][] = [
  ['https://__ss_origin__.invalid/__ss_base__', 'https://mail-manager.dev'],
  ['https://__ss_docs_url__.invalid', 'https://docs.example.com'],
  ['https://__ss_repository_url__.invalid', 'https://git.example.com/mail-manager'],
  ['https://__ss_app_url__.invalid', bare ? '' : 'https://app.example.com'],
  ['https://__ss_imprint_url__.invalid', bare ? '' : 'https://example.com/imprint'],
  ['https://__ss_privacy_url__.invalid', bare ? '' : 'https://example.com/privacy'],
  ['/__ss_base__', ''],
]

const types: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.txt': 'text/plain; charset=utf-8',
  '.xml': 'application/xml',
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

function policy(html: string): string {
  const hashes = [...html.matchAll(/<script(?![^>]*\ssrc=)([^>]*)>([\s\S]*?)<\/script>/g)]
    .filter((match) => !match[1]!.includes('application/'))
    .map((match) => `'sha256-${createHash('sha256').update(match[2]!).digest('base64')}'`)
  return [
    "default-src 'self'",
    `script-src 'self' ${hashes.join(' ')}`,
    "style-src 'self'",
    "style-src-attr 'unsafe-inline'",
    "img-src 'self' data:",
    "frame-ancestors 'none'",
  ].join('; ')
}

createServer(async (request, response) => {
  const url = new URL(request.url ?? '/', `http://127.0.0.1:${port}`)
  const file = await find(url.pathname)
  const path = file ?? join(root, '404.html')
  let content: Buffer | string = await readFile(path)
  if (['.html', '.js', '.css', '.json', '.txt', '.xml'].includes(extname(path))) {
    content = settings.reduce((text, [from, to]) => text.replaceAll(from, to), content.toString())
    // As static-server does: an element whose addresses are all empty leaves the page.
    content = content.replace(/<(li|nav)\b[^>]*\sdata-ss-any="\s*"[^>]*>[\s\S]*?<\/\1>/g, '')
  }
  response.writeHead(file ? 200 : 404, {
    'Content-Type': types[extname(path)] ?? 'application/octet-stream',
    ...(extname(path) === '.html' ? { 'Content-Security-Policy': policy(content.toString()) } : {}),
  })
  response.end(content)
}).listen(port, '127.0.0.1', () => {
  console.log(`Landing page on http://127.0.0.1:${port}`)
})
