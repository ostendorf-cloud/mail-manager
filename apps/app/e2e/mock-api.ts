// SPDX-License-Identifier: Elastic-2.0

// A small stand-in for the mail-manager API, for the browser tests. It answers the calls of the web
// app and keeps the changes in memory. It is not a server.
// `POST /__mock/reset` puts the data back, `POST /__mock/empty` removes the mailboxes and messages,
// `POST /__mock/sign-in-failed` breaks the mailbox, `POST /__mock/no-move` takes away moving,
// `POST /__mock/arrive` reports a new message, `POST /__mock/no-trash` takes away the trash,
// `POST /__mock/push` turns notifications on, `POST /__mock/other-browser` adds another browser,
// `POST /__mock/no-model` takes the model away and `POST /__mock/second-mailbox` adds a mailbox.
// A cleanup stays running until it is stopped. `POST /__mock/github` adds two lists with proposals of
// a rule, `POST /__mock/suggest` adds a suggested rule and `POST /__mock/two-mailboxes` adds a
// mailbox and a rule for each of the two, and `POST /__mock/example?locale=de-DE` loads the invented
// day of the screenshots. `POST /__mock/filed` adds mail that a rule moved by itself,
// `POST /__mock/held` adds a held rule and `POST /__mock/begun` a run that stopped in its first
// batch. `GET /__mock/calls` lists the changing requests.
import { createHash } from 'node:crypto'
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http'
import {
  addFiled,
  addGitHubLists,
  addBegunRun,
  addMovingRule,
  addSecondMailbox,
  id,
  mailboxId,
  seed,
  senders,
  suggestion,
  today,
  type State,
  type StoredMessage,
} from './data.ts'
import { exampleDay } from './example-day.ts'

const port = Number(process.env.E2E_API_PORT ?? 8791)
const appOrigin = process.env.E2E_APP_ORIGIN ?? 'http://127.0.0.1:4191'
const self = `http://127.0.0.1:${port}`
const cookie = 'mock_session'

let state: State = seed()
let counter = 50_000
let calls: { method: string; path: string; body: unknown }[] = []
const streams = new Set<ServerResponse>()

function publish(event: 'messages' | 'mailboxes' | 'cleanup') {
  for (const stream of streams) stream.write(`event: ${event}\ndata: {}\n\n`)
}

function send(response: ServerResponse, status: number, body?: unknown) {
  if (body === undefined) {
    response.writeHead(status).end()
    return
  }
  const type = status >= 400 ? 'application/problem+json' : 'application/json'
  response.writeHead(status, { 'Content-Type': type }).end(JSON.stringify(body))
}

const problem = (response: ServerResponse, status: number, code: string) =>
  send(response, status, { title: code, status, code })

async function read(request: IncomingMessage): Promise<Record<string, unknown>> {
  let text = ''
  for await (const chunk of request) text += chunk
  return text ? JSON.parse(text) : {}
}

const view = ({ group: _group, reply_to: _replyTo, ...message }: StoredMessage) => message

function ofDay(date: string) {
  return date === today() ? state.messages : []
}

/** What the rules did by themselves, one entry per rule. */
function automaticOf(messages: StoredMessage[]) {
  const done = messages.filter((message) => message.action?.automatic)
  return [...new Set(done.map((message) => message.rule_id))].map((rule_id) => {
    const own = done.filter((message) => message.rule_id === rule_id)
    return {
      rule_id,
      done: own.length,
      failed: 0,
      undoable: own.filter((message) => !message.action!.undo_state).length,
    }
  })
}

function day(date: string) {
  const messages = ofDay(date)
  const count = (group: string) => messages.filter((message) => message.group === group).length
  const grouped = messages.filter((message) => message.state === 'grouped')
  const lists = [...new Set(grouped.flatMap((message) => message.list_id ?? []))]
    .map((list_id) => {
      const all = grouped.filter((message) => message.list_id === list_id)
      return {
        list_id,
        count: all.length,
        unread: all.filter((message) => !message.seen).length,
        in_inbox: all.filter((message) => message.in_inbox).length,
        open_proposals: all.filter((message) => message.action?.state === 'proposed').length,
      }
    })
    .sort((a, b) => b.count - a.count)
  return {
    date,
    counts: {
      needs_you: count('needs_you'),
      info: count('info'),
      newsletter: count('newsletter'),
      automated: count('automated'),
      not_summarized: count('not_summarized'),
    },
    lists,
    mailboxes: state.mailboxes,
    automatic: automaticOf(messages),
  }
}

createServer(async (request, response) => {
  const url = new URL(request.url ?? '/', self)
  const path = url.pathname
  const method = request.method ?? 'GET'

  response.setHeader('Access-Control-Allow-Origin', appOrigin)
  response.setHeader('Access-Control-Allow-Credentials', 'true')
  response.setHeader('Vary', 'Origin')
  if (method === 'OPTIONS') {
    response.setHeader('Access-Control-Allow-Methods', 'GET, POST, PUT, PATCH, DELETE')
    response.setHeader('Access-Control-Allow-Headers', 'Content-Type')
    return send(response, 204)
  }

  if (path === '/health') return send(response, 200, {})
  if (path === '/__mock/calls') return send(response, 200, calls)
  if (path.startsWith('/__mock/')) {
    const action = path.slice('/__mock/'.length)
    if (action === 'reset') {
      state = seed()
      calls = []
    }
    if (action === 'empty') state = { ...state, mailboxes: [], messages: [] }
    if (action === 'sign-in-failed') {
      state.mailboxes[0]!.state = 'sign_in_failed'
      state.mailboxes[0]!.error_code = 'sign_in_failed'
    }
    if (action === 'no-move') state.mailboxes[0]!.move_supported = false
    if (action === 'no-trash') state.noTrash = true
    if (action === 'second-mailbox') {
      state.mailboxes.push({ ...state.mailboxes[0]!, id: id(counter++), name: 'Work' })
    }
    if (action === 'no-model') state.me.model_configured = false
    // Any 65 bytes do: the browser of a test reaches no push service.
    if (action === 'push') state.me.push_public_key = Buffer.alloc(65, 4).toString('base64url')
    if (action === 'other-browser') {
      state.browsers.push({
        id: id(counter++),
        label: 'Safari, iPhone',
        fingerprint: '0'.repeat(64),
        created_at: '2026-12-01T08:00:00Z',
      })
    }
    if (action === 'github') addGitHubLists(state)
    if (action === 'example') {
      state = exampleDay(url.searchParams.get('locale') === 'de-DE' ? 'de-DE' : 'en-US')
    }
    if (action === 'filed') addFiled(state)
    if (action === 'held') addMovingRule(state, { automatic: true, held_count: 1200 })
    if (action === 'begun') addBegunRun(state)
    if (action === 'two-mailboxes') addSecondMailbox(state)
    if (action === 'suggest') state.suggestions = [suggestion(state)]
    if (action === 'arrive') {
      const first = state.messages[0]!
      state.messages.unshift({ ...first, id: id(counter++), subject: 'Just arrived', action: undefined })
      publish('messages')
    }
    return send(response, 204)
  }

  if (path === '/v1/auth/login') {
    response.writeHead(302, {
      'Set-Cookie': `${cookie}=1; Path=/; HttpOnly; SameSite=Lax`,
      Location: `${appOrigin}/${url.searchParams.get('locale') ?? 'en-US'}`,
    })
    return response.end()
  }

  if (!request.headers.cookie?.includes(`${cookie}=1`)) return problem(response, 401, 'unauthenticated')

  const body = method === 'POST' || method === 'PUT' || method === 'PATCH' ? await read(request) : {}
  if (method !== 'GET') calls.push({ method, path, body })

  if (path === '/v1/auth/logout') {
    response.setHeader('Set-Cookie', `${cookie}=; Path=/; Max-Age=0`)
    return send(response, 204)
  }
  if (path === '/v1/events') {
    response.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-store' })
    response.write(': connected\n\n')
    streams.add(response)
    request.on('close', () => streams.delete(response))
    return
  }
  if (path === '/v1/me') {
    if (method === 'DELETE') {
      response.setHeader('Set-Cookie', `${cookie}=; Path=/; Max-Age=0`)
      return send(response, 204)
    }
    if (method === 'PATCH') state.me = { ...state.me, ...body }
    return send(response, 200, state.me)
  }

  const [, , resource, item, action] = path.split('/')

  if (resource === 'rule-suggestions') {
    if (!item) return send(response, 200, { items: state.suggestions })
    state.suggestions = state.suggestions.filter((entry) => entry.id !== item)
    return send(response, 204)
  }

  if (resource === 'push-subscriptions') {
    if (method === 'GET') return send(response, 200, { items: state.browsers })
    if (method === 'DELETE') {
      state.browsers = state.browsers.filter((browser) => browser.id !== item)
      return send(response, 204)
    }
    const browser = {
      id: id(counter++),
      label: String(body.label),
      fingerprint: createHash('sha256').update(String(body.endpoint)).digest('hex'),
      created_at: new Date().toISOString(),
    }
    state.browsers.push(browser)
    return send(response, 201, browser)
  }

  if (resource === 'rules') {
    if (item === 'preview') {
      const word = String(body.subject ?? body.sender ?? '').toLowerCase()
      const matches = state.messages.filter((message) =>
        `${message.subject} ${message.sender_address}`.toLowerCase().includes(word),
      )
      return send(response, 200, {
        matches: matches.length,
        decided_earlier: state.rules.length && body.place === 'last' ? 1 : 0,
        sample: matches.slice(0, 5).map(view),
      })
    }
    if (!item) {
      if (method === 'GET') return send(response, 200, { items: state.rules })
      const { place, ...fields } = body
      const rule = { ...(fields as State['rules'][number]), id: id(counter++), automatic: false }
      if (place === 'first') state.rules.unshift(rule)
      else state.rules.push(rule)
      return send(response, 201, rule)
    }
    const index = state.rules.findIndex((rule) => rule.id === item)
    if (index < 0) return problem(response, 404, 'not_found')
    const found = state.rules[index]!
    if (action === 'preview') {
      const items = state.messages.filter((message) => message.sender_address === found.sender)
      return send(response, 200, { matches: items.length, items: items.map(view) })
    }
    if (action === 'switch-on' || action === 'switch-off' || action === 'continue') {
      found.automatic = action === 'switch-on' || (action === 'continue' && found.automatic)
      delete found.held_count
      return send(response, 200, found)
    }
    if (action === 'runs') {
      const run = {
        id: id(counter++),
        rule_id: found.id,
        mailbox_id: body.mailbox_id as string,
        kind: 'move' as const,
        target_folder: found.target_folder,
        also_mark_read: false,
        state: 'counting' as const,
        read_count: 0,
        inbox_count: 40,
        total_count: 0,
        processed_count: 0,
        skipped_count: 0,
        undone_count: 0,
        lost_count: 0,
        undoable_count: 0,
        created_at: new Date().toISOString(),
      }
      state.runs = [run]
      setTimeout(() => {
        Object.assign(run, { state: 'preview', read_count: 40, total_count: 3 })
        publish('cleanup')
      }, 300)
      return send(response, 201, run)
    }
    if (action === 'move') {
      const [moved] = state.rules.splice(index, 1)
      state.rules.splice(body.index as number, 0, moved!)
      return send(response, 200, { items: state.rules })
    }
    if (method === 'DELETE') {
      state.rules.splice(index, 1)
      return send(response, 204)
    }
    state.rules[index] = { ...(body as State['rules'][number]), id: item, automatic: false }
    return send(response, 200, state.rules[index])
  }

  if (resource === 'rule-runs') {
    if (!item) return send(response, 200, { items: state.runs })
    const run = state.runs.find((entry) => entry.id === item)
    if (!run) return problem(response, 404, 'not_found')
    if (action === 'sample') {
      return send(response, 200, {
        items: [
          {
            sender_name: 'Jamie',
            sender_address: 'jamie@example.com',
            subject: 'An old invoice',
            received_at: '2026-01-05T08:00:00Z',
          },
        ],
      })
    }
    if (action === 'confirm') {
      Object.assign(run, { state: 'done', processed_count: run.total_count, undoable_count: run.total_count })
    }
    if (action === 'stop') state.runs = []
    if (action === 'undo')
      Object.assign(run, { undo_state: 'done', undone_count: run.undoable_count, undoable_count: 0 })
    publish('cleanup')
    return send(response, 200, run)
  }

  if (resource === 'days') return send(response, 200, day(item!))

  if (resource === 'messages' && !item) {
    const limit = Number(url.searchParams.get('limit') ?? 50)
    const offset = Number(url.searchParams.get('cursor') ?? 0)
    const category = url.searchParams.get('category')
    const list = url.searchParams.get('list_id')
    const by = url.searchParams.get('automatic_by')
    const all = ofDay(url.searchParams.get('date') ?? '').filter(
      (message) =>
        (!by || (message.action?.automatic === true && message.rule_id === by)) &&
        (!category || (message.group === category && message.state !== 'grouped')) &&
        (!list || (message.list_id === list && message.state === 'grouped')),
    )
    return send(response, 200, {
      items: all.slice(offset, offset + limit).map(view),
      ...(offset + limit < all.length ? { next_cursor: String(offset + limit) } : {}),
    })
  }

  if (resource === 'messages') {
    const message = state.messages.find((m) => m.id === item)
    if (!message) return problem(response, 404, 'not_found')
    if (action === 'content') {
      if (message.subject === 'Your parcel arrived') return problem(response, 409, 'message_gone')
      return send(response, 200, {
        text: 'Hello,\n<script>alert(1)</script> see https://evil.example.com',
        truncated: true,
      })
    }
    if (action === 'reply-proposals') {
      const note = (body.note as string | undefined) ?? ''
      return send(response, 200, {
        text: `Hello,\n\nThursday suits me. ${note}`.trim(),
        recipient_name: message.sender_name,
        recipient_address: message.reply_to ?? message.sender_address,
        recipient_differs: message.reply_to !== undefined,
        subject: `Re: ${message.subject}`,
      })
    }
    if (action === 'drafts') return send(response, 201, { folder: 'Drafts' })
    if (action === 'actions') {
      const created = { id: id(counter++), proposed_by: 'person', state: 'confirmed', ...body }
      message.action = created as StoredMessage['action']
      publish('messages')
      return send(response, 201, created)
    }
    return send(response, 200, view(message))
  }

  if (resource === 'actions') {
    if (!item) {
      const ids = body.message_ids as string[]
      if (ids.length > 100) return problem(response, 400, 'invalid_request')
      const items = ids.map((messageId) => {
        const message = state.messages.find((m) => m.id === messageId)
        if (!message) return { id: messageId, result: 'not_found' }
        message.action = {
          id: id(counter++),
          kind: body.kind as 'archive',
          proposed_by: 'person',
          state: 'confirmed',
        }
        return { id: messageId, result: 'confirmed' }
      })
      publish('messages')
      return send(response, 200, { items })
    }
    const ids = body.ids as string[]
    if (ids.length > 100) return problem(response, 400, 'invalid_request')
    if (item === 'undo') {
      const items = ids.map((actionId) => {
        const found = state.messages.find((m) => m.action?.id === actionId)?.action
        if (!found?.automatic || found.undo_state) return { id: actionId, result: 'not_open' }
        found.undo_state = 'done'
        return { id: actionId, result: 'undo_requested' }
      })
      publish('messages')
      return send(response, 200, { items })
    }
    const next = item === 'confirm' ? 'confirmed' : 'dismissed'
    const items = ids.map((actionId) => {
      const found = state.messages.find((m) => m.action?.id === actionId)?.action
      if (found?.state !== 'proposed') return { id: actionId, result: 'not_open' }
      found.state = next
      return { id: actionId, result: next }
    })
    publish('messages')
    return send(response, 200, { items })
  }

  if (resource === 'senders') {
    return send(response, 200, {
      web_url: 'https://shop.example.com/unsubscribe?reader=1',
      mail_url: 'mailto:leave@shop.example.com?subject=unsubscribe',
    })
  }

  if (resource === 'cleanups') {
    const cleanup = state.cleanups.find((c) => c.id === item)
    if (!cleanup) return problem(response, 404, 'not_found')
    if (action === 'confirm' && cleanup.state === 'preview') {
      cleanup.state = 'running'
      cleanup.processed_count = 100
    }
    if (action === 'stop' && cleanup.state === 'running') cleanup.state = 'stopped'
    publish('cleanup')
    return send(response, 200, cleanup)
  }

  if (resource === 'mailboxes') {
    if (!item) {
      if (method === 'GET') return send(response, 200, { items: state.mailboxes })
      if (body.password === 'wrong') return problem(response, 422, 'sign_in_failed')
      const { password: _password, ...fields } = body
      const mailbox = {
        ...(fields as unknown as State['mailboxes'][number]),
        id: state.mailboxes.length ? id(counter++) : mailboxId,
        state: 'active' as const,
        proposal_folders: [],
        move_supported: true,
      }
      state.mailboxes.push(mailbox)
      publish('mailboxes')
      return send(response, 201, mailbox)
    }
    const mailbox = state.mailboxes.find((m) => m.id === item)
    if (!mailbox) return problem(response, 404, 'not_found')
    if (action === 'sync') return send(response, 202)
    // Only the first mailbox has an inbox that was scanned.
    const first = mailbox.id === mailboxId
    if (action === 'scan') {
      if (path.endsWith('/stop')) {
        delete state.scan.current
        publish('cleanup')
        return send(response, 204)
      }
      if (method === 'GET') return send(response, 200, first ? state.scan : {})
      // The mock reads the inbox at once: the finished scan is there with the next read.
      const scan = { read_count: 150, total_count: 150, started_at: new Date().toISOString() }
      state.scan = { finished: { ...scan, state: 'done', finished_at: scan.started_at } }
      state.senders = senders()
      publish('cleanup')
      return send(response, 202, state.scan.finished)
    }
    if (action === 'senders') return send(response, 200, { items: first ? state.senders : [] })
    if (action === 'cleanups') {
      if (method === 'GET') {
        const items = first ? state.cleanups.filter((c) => c.state !== 'preview') : []
        return send(response, 200, { items })
      }
      const sender = state.senders.find((s) => s.id === body.sender_id)
      const created = {
        id: id(counter++),
        kind: body.kind as 'delete',
        state: 'preview' as const,
        ...(body.kind === 'delete' ? { target_folder: 'Trash' } : {}),
        ...(sender ? { sender_address: sender.sender_address } : {}),
        ...(body.older_than ? { older_than: body.older_than as string } : {}),
        total_count: sender?.total ?? 150,
        processed_count: 0,
        skipped_count: 0,
        created_at: new Date().toISOString(),
      }
      state.cleanups.unshift(created)
      return send(response, 201, {
        ...created,
        sample: [
          {
            sender_name: 'Weekly News',
            sender_address: 'news@shop.example.com',
            subject: '<b>Issue</b> 52',
            received_at: '2026-12-20T08:00:00Z',
          },
        ],
      })
    }
    if (action === 'folders' && method === 'POST') {
      const name = body.parent ? `${body.parent}/${body.name}` : String(body.name)
      state.folders.push(name)
      return send(response, 201, { name, archive: false, trash: false, drafts: false })
    }
    if (action === 'folders') {
      return send(response, 200, {
        items: state.folders
          .filter((name) => !(state.noTrash && name === 'Trash'))
          .map((name) => ({
            name,
            archive: name === 'Archive',
            trash: name === 'Trash',
            drafts: name === 'Drafts',
          })),
        move_supported: mailbox.move_supported,
      })
    }
    if (method === 'DELETE') {
      state.mailboxes = state.mailboxes.filter((m) => m !== mailbox)
      return send(response, 204)
    }
    if (method === 'PATCH') {
      const { password, ...changes } = body
      Object.assign(mailbox, changes)
      if (password) {
        mailbox.state = 'active'
        delete mailbox.error_code
      }
    }
    return send(response, 200, mailbox)
  }

  return problem(response, 404, 'not_found')
}).listen(port, '127.0.0.1', () => {
  console.log(`Mock API on ${self}`)
})
