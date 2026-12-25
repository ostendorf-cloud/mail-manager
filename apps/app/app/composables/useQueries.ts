// SPDX-License-Identifier: Elastic-2.0

import { useInfiniteQuery, useQuery } from '@pinia/colada'
import type { MessagePage, RulePreviewRequest } from '@mail-manager/api-client'
import type { MaybeRefOrGetter } from 'vue'

// Every server read of the app. The first part of each key is a root that the mutations and the
// live events invalidate.

/** The body of a successful answer. The client throws for every failure. */
export function body<T>(result: { data?: T }): T {
  if (result.data === undefined) throw new Error('The API answered without a body')
  return result.data
}

/** The messages of one group of a day, of one list or of what one rule did by itself. */
export type MessageFilter =
  | { category: 'needs_you' | 'info' | 'newsletter' | 'automated' | 'not_summarized' }
  | { list_id: string }
  | { automatic_by: string }

export function useDayQuery(date: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['messages', 'day', toValue(date)],
    query: async ({ signal }) =>
      body(await $api.GET('/v1/days/{date}', { params: { path: { date: toValue(date) } }, signal })),
  })
}

/** Reads one page of the messages of a day. */
export function useMessagePageReader() {
  const { $api } = useNuxtApp()
  return async (
    date: string,
    filter: MessageFilter,
    limit: number,
    cursor?: string,
    signal?: AbortSignal,
  ): Promise<MessagePage> =>
    body(
      await $api.GET('/v1/messages', {
        params: { query: { date, ...filter, limit, ...(cursor ? { cursor } : {}) } },
        signal,
      }),
    )
}

export const pageSize = 50

export function useMessagesQuery(date: MaybeRefOrGetter<string>, filter: MaybeRefOrGetter<MessageFilter>) {
  const read = useMessagePageReader()
  return useInfiniteQuery({
    key: () => {
      const value = toValue(filter)
      if ('automatic_by' in value) return ['messages', 'automatic', toValue(date), value.automatic_by]
      return 'list_id' in value
        ? ['messages', 'list', toValue(date), value.list_id]
        : ['messages', 'group', toValue(date), value.category]
    },
    query: ({ pageParam, signal }) =>
      read(toValue(date), toValue(filter), pageSize, pageParam || undefined, signal),
    initialPageParam: '',
    getNextPageParam: (page) => page.next_cursor,
  })
}

export function useMessageQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['messages', 'one', toValue(id)],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/messages/{message_id}', {
          params: { path: { message_id: toValue(id) } },
          signal,
        }),
      ),
  })
}

/** The text of a mail. It is read on request and not kept, as the server keeps none either. */
export function useContentQuery(id: MaybeRefOrGetter<string>, wanted: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['content', toValue(id)],
    enabled: () => toValue(wanted),
    staleTime: Infinity,
    gcTime: 0,
    refetchOnWindowFocus: false,
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/messages/{message_id}/content', {
          params: { path: { message_id: toValue(id) } },
          signal,
        }),
      ),
  })
}

export function useMailboxesQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['mailboxes'],
    query: async ({ signal }) => body(await $api.GET('/v1/mailboxes', { signal })).items,
  })
}

/** The folders, which the server reads from the mailbox at the time of the request. */
export function useFoldersQuery(
  mailboxId: MaybeRefOrGetter<string>,
  wanted: MaybeRefOrGetter<boolean> = true,
) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['folders', toValue(mailboxId)],
    enabled: () => toValue(wanted) && toValue(mailboxId) !== '',
    staleTime: 60_000,
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/mailboxes/{mailbox_id}/folders', {
          params: { path: { mailbox_id: toValue(mailboxId) } },
          signal,
        }),
      ),
  })
}

export function useScanQuery(mailboxId: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['cleanup', 'scan', toValue(mailboxId)],
    enabled: () => toValue(mailboxId) !== '',
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/mailboxes/{mailbox_id}/scan', {
          params: { path: { mailbox_id: toValue(mailboxId) } },
          signal,
        }),
      ),
  })
}

export function useSendersQuery(mailboxId: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useInfiniteQuery({
    key: () => ['cleanup', 'senders', toValue(mailboxId)],
    enabled: () => toValue(mailboxId) !== '',
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/mailboxes/{mailbox_id}/senders', {
          params: {
            path: { mailbox_id: toValue(mailboxId) },
            query: { limit: pageSize, ...(pageParam ? { cursor: pageParam } : {}) },
          },
          signal,
        }),
      ),
    initialPageParam: '',
    getNextPageParam: (page) => page.next_cursor,
  })
}

export function useCleanupsQuery(mailboxId: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['cleanup', 'list', toValue(mailboxId)],
    enabled: () => toValue(mailboxId) !== '',
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/mailboxes/{mailbox_id}/cleanups', {
          params: { path: { mailbox_id: toValue(mailboxId) } },
          signal,
        }),
      ).items,
  })
}

/** The addresses to unsubscribe. They often hold a token of the reader, so they are not kept. */
export function useUnsubscribeQuery(senderId: MaybeRefOrGetter<string>, wanted: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['unsubscribe', toValue(senderId)],
    enabled: () => toValue(wanted) && toValue(senderId) !== '',
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/senders/{sender_id}/unsubscribe', {
          params: { path: { sender_id: toValue(senderId) } },
          signal,
        }),
      ),
  })
}

/** The browsers that get notifications. */
export function usePushSubscriptionsQuery(wanted: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['push'],
    enabled: () => toValue(wanted),
    query: async ({ signal }) => body(await $api.GET('/v1/push-subscriptions', { signal })).items,
  })
}

export function useRulesQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['rules'],
    query: async ({ signal }) => body(await $api.GET('/v1/rules', { signal })).items,
  })
}

export function useSuggestionsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['rule-suggestions'],
    query: async ({ signal }) => body(await $api.GET('/v1/rule-suggestions', { signal })).items,
  })
}

/** What a rule would match. Nothing is read without one. */
export function useRulePreviewQuery(request: MaybeRefOrGetter<RulePreviewRequest | null>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['rules', 'preview', JSON.stringify(toValue(request))],
    enabled: () => toValue(request) !== null,
    query: async ({ signal }) =>
      body(await $api.POST('/v1/rules/preview', { body: toValue(request)!, signal })),
  })
}

/** What switching a rule on would have done lately. */
export function useRuleEffectQuery(id: MaybeRefOrGetter<string>, wanted: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['rules', 'effect', toValue(id)],
    enabled: () => toValue(wanted) && toValue(id) !== '',
    staleTime: 0,
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/rules/{rule_id}/preview', {
          params: { path: { rule_id: toValue(id) } },
          signal,
        }),
      ),
  })
}

export function useRuleRunsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['cleanup', 'rule-runs'],
    query: async ({ signal }) => body(await $api.GET('/v1/rule-runs', { signal })).items,
  })
}

export function useRuleRunSampleQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['cleanup', 'rule-run-sample', toValue(id)],
    enabled: () => toValue(id) !== '',
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/rule-runs/{run_id}/sample', {
          params: { path: { run_id: toValue(id) } },
          signal,
        }),
      ).items,
  })
}
