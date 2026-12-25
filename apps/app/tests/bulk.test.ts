// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import type { Message, MessagePage, Result } from '../../../packages/api-client/src/index'
import { batches, openProposals, sendBatches, undoable, walkPages } from '../app/utils/bulk'

const message = (n: number, action?: Message['action']): Message => ({
  id: `m${n}`,
  mailbox_id: 'b',
  sender_name: '',
  sender_address: 'a@example.com',
  subject: '',
  received_at: '2026-12-25T08:00:00Z',
  seen: false,
  in_inbox: true,
  state: 'summarized',
  recipients: [],
  ...(action ? { action } : {}),
})

describe('walkPages', () => {
  it('follows the cursor to the end and keeps each message once', async () => {
    const pages: Record<string, MessagePage> = {
      '': { items: [message(1), message(2)], next_cursor: 'a' },
      a: { items: [message(2), message(3)], next_cursor: 'b' },
      b: { items: [message(4)] },
    }
    const read = async (cursor?: string) => pages[cursor ?? '']!
    expect((await walkPages(read)).map((item) => item.id)).toEqual(['m1', 'm2', 'm3', 'm4'])
  })

  it('stops when the API repeats a page', async () => {
    await expect(walkPages(async () => ({ items: [], next_cursor: 'a' }))).rejects.toThrow()
  })
})

describe('openProposals', () => {
  it('takes only proposals and counts them by kind', () => {
    const action = (id: string, kind: 'archive' | 'move', state: 'proposed' | 'done') => ({
      id,
      kind,
      state,
      proposed_by: 'model' as const,
    })
    const result = openProposals([
      message(1, action('a1', 'archive', 'proposed')),
      message(2, action('a2', 'move', 'proposed')),
      message(3, action('a3', 'move', 'done')),
      message(4),
    ])
    expect(result).toEqual({ ids: ['a1', 'a2'], kinds: { archive: 1, move: 1, mark_read: 0 } })
  })
})

describe('undoable', () => {
  it('takes what a rule did by itself and is not undone', () => {
    const done = (id: string, values: Partial<NonNullable<Message['action']>> = {}) =>
      message(1, {
        id,
        kind: 'move',
        proposed_by: 'rule',
        state: 'done',
        automatic: true,
        ...values,
      })
    const messages = [
      done('plain'),
      done('failed-before', { undo_state: 'failed' }),
      done('asked', { undo_state: 'requested' }),
      done('undone', { undo_state: 'done' }),
      done('running', { state: 'confirmed' }),
      done('by-click', { automatic: false }),
    ]
    expect(undoable(messages)).toEqual(['plain', 'failed-before'])
  })

  it('counts a taken undo', async () => {
    const outcome = await sendBatches(['a'], async () => [{ id: 'a', result: 'undo_requested' }])
    expect(outcome).toMatchObject({ confirmed: 1, refused: {} })
  })
})

describe('sendBatches', () => {
  const ids = Array.from({ length: 230 }, (_, n) => String(n))

  it('cuts into batches of at most 100', () => {
    expect(batches(ids).map((batch) => batch.length)).toEqual([100, 100, 30])
  })

  it('counts what was taken and what was refused', async () => {
    const outcome = await sendBatches(ids, async (batch) =>
      batch.map((id, n): Result => ({ id, result: n === 0 ? 'not_open' : 'confirmed' })),
    )
    expect(outcome).toMatchObject({ confirmed: 227, refused: { not_open: 3 }, unsent: 0 })
  })

  it('stops at a failed request and says how many were not sent', async () => {
    let sent = 0
    const outcome = await sendBatches(ids, async (batch) => {
      if (sent++ === 1) throw new Error('offline')
      return batch.map((id): Result => ({ id, result: 'confirmed' }))
    })
    expect(outcome).toMatchObject({ confirmed: 100, unsent: 130 })
    expect(sent).toBe(2)
  })
})
