// SPDX-License-Identifier: Elastic-2.0

import type {
  ActionKind,
  DayList,
  Group,
  Message,
  MessagePage,
  Result,
  ResultCode,
} from '@mail-manager/api-client'

// Actions on many messages. A group can hold several hundred, the list of messages is paged and a
// call that changes something takes at most 100 ids.

export const batchSize = 100

/** Every message of a paged list. */
export async function walkPages(read: (cursor?: string) => Promise<MessagePage>): Promise<Message[]> {
  const items = new Map<string, Message>()
  const seen = new Set<string>()
  let cursor: string | undefined
  do {
    const page = await read(cursor)
    // A message can move to the next page while the pages are read.
    for (const item of page.items) items.set(item.id, item)
    cursor = page.next_cursor
    if (cursor !== undefined && seen.has(cursor)) throw new Error('The API repeated a page')
    if (cursor !== undefined) seen.add(cursor)
  } while (cursor !== undefined)
  return [...items.values()]
}

/**
 * The messages of a group and of the lists shown in it that have open proposals, so one click
 * confirms them all.
 */
export async function walkGroup(
  read: (filter: { category: Group } | { list_id: string }, cursor?: string) => Promise<MessagePage>,
  group: Group,
  loose: number,
  lists: DayList[],
): Promise<Message[]> {
  const items = loose > 0 ? await walkPages((cursor) => read({ category: group }, cursor)) : []
  for (const list of lists.filter((entry) => entry.open_proposals > 0)) {
    items.push(...(await walkPages((cursor) => read({ list_id: list.list_id }, cursor))))
  }
  return items
}

/** The open proposals of the messages: the ids of the actions and how many of each kind. */
export function openProposals(messages: Message[]) {
  const ids: string[] = []
  const kinds: Record<ActionKind, number> = { archive: 0, move: 0, mark_read: 0 }
  for (const message of messages) {
    if (message.action?.state !== 'proposed') continue
    ids.push(message.action.id)
    kinds[message.action.kind] += 1
  }
  return { ids, kinds }
}

/** What "Undo all" takes: the actions a rule did by itself that are not undone yet. */
export function undoable(messages: Message[]): string[] {
  return messages.flatMap(({ action }) =>
    action?.automatic && action.state === 'done' && (!action.undo_state || action.undo_state === 'failed')
      ? [action.id]
      : [],
  )
}

export function batches<T>(items: T[], size = batchSize): T[][] {
  const result: T[][] = []
  for (let start = 0; start < items.length; start += size) result.push(items.slice(start, start + size))
  return result
}

/** The results that say the server took an id. */
export type Taken = 'confirmed' | 'dismissed' | 'undo_requested'

export const taken = (result: ResultCode): result is Taken =>
  result === 'confirmed' || result === 'dismissed' || result === 'undo_requested'

export interface BulkOutcome {
  /** Ids the server took. */
  confirmed: number
  /** Ids the server refused, by reason. */
  refused: Partial<Record<Exclude<ResultCode, Taken>, number>>
  /** Ids of batches that were not answered, and the error of the first one. */
  unsent: number
  error: unknown
}

/** Sends the ids in batches, one after the other. A failed request stops the run. */
export async function sendBatches(
  ids: string[],
  send: (batch: string[]) => Promise<Result[]>,
): Promise<BulkOutcome> {
  const outcome: BulkOutcome = { confirmed: 0, refused: {}, unsent: 0, error: null }
  let done = 0
  for (const batch of batches(ids)) {
    let results: Result[]
    try {
      results = await send(batch)
    } catch (error) {
      outcome.unsent = ids.length - done
      outcome.error = error
      break
    }
    done += batch.length
    for (const { result } of results) {
      if (taken(result)) outcome.confirmed += 1
      else outcome.refused[result] = (outcome.refused[result] ?? 0) + 1
    }
  }
  return outcome
}
