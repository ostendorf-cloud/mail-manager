// SPDX-License-Identifier: Elastic-2.0

import { useMutation, useQueryCache } from '@pinia/colada'
import type { ActionKind, Schemas } from '@mail-manager/api-client'

/** Every change the app makes. A change refreshes the reads it touches. */
export function useMutations() {
  const { $api } = useNuxtApp()
  const cache = useQueryCache()

  function refresh(...roots: string[]) {
    for (const root of roots) void cache.invalidateQueries({ key: [root] })
  }

  const updateMe = useMutation({
    mutation: async (changes: Schemas['MeUpdate']) => body(await $api.PATCH('/v1/me', { body: changes })),
    // The day of a message depends on the time zone.
    onSettled: () => refresh('messages'),
  })

  const deleteMe = useMutation({
    mutation: async () => {
      await $api.DELETE('/v1/me')
    },
  })

  const createMailbox = useMutation({
    mutation: async (input: Schemas['MailboxCreate']) =>
      body(await $api.POST('/v1/mailboxes', { body: input })),
    onSettled: () => refresh('mailboxes', 'messages'),
  })

  const updateMailbox = useMutation({
    mutation: async (input: { id: string; changes: Schemas['MailboxUpdate'] }) =>
      body(
        await $api.PATCH('/v1/mailboxes/{mailbox_id}', {
          params: { path: { mailbox_id: input.id } },
          body: input.changes,
        }),
      ),
    onSettled: () => refresh('mailboxes', 'messages'),
  })

  const deleteMailbox = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/mailboxes/{mailbox_id}', { params: { path: { mailbox_id: id } } })
    },
    onSettled: () => refresh('mailboxes', 'messages'),
  })

  const syncMailbox = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/mailboxes/{mailbox_id}/sync', { params: { path: { mailbox_id: id } } })
    },
  })

  /** Confirms or dismisses up to 100 proposals. The caller refreshes after the last batch. */
  async function decide(decision: 'confirm' | 'dismiss', ids: string[]) {
    return body(await $api.POST(`/v1/actions/${decision}`, { body: { ids } })).items
  }

  /** The same action for up to 100 messages. The caller refreshes after the last batch. */
  async function actOnMessages(kind: ActionKind, messageIds: string[]) {
    return body(await $api.POST('/v1/actions', { body: { kind, message_ids: messageIds } })).items
  }

  /** Undoes up to 100 actions of rules. The caller refreshes after the last batch. */
  async function undoActions(ids: string[]) {
    return body(await $api.POST('/v1/actions/undo', { body: { ids } })).items
  }

  const decideOne = useMutation({
    mutation: async (input: { decision: 'confirm' | 'dismiss'; id: string }) =>
      (await decide(input.decision, [input.id]))[0],
    onSettled: () => refresh('messages'),
  })

  const actOnMessage = useMutation({
    mutation: async (input: { id: string; action: Schemas['ActionCreate'] }) =>
      body(
        await $api.POST('/v1/messages/{message_id}/actions', {
          params: { path: { message_id: input.id } },
          body: input.action,
        }),
      ),
    onSettled: () => refresh('messages'),
  })

  const startScan = useMutation({
    mutation: async (id: string) =>
      body(await $api.POST('/v1/mailboxes/{mailbox_id}/scan', { params: { path: { mailbox_id: id } } })),
    onSettled: () => refresh('cleanup'),
  })

  const stopScan = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/mailboxes/{mailbox_id}/scan/stop', { params: { path: { mailbox_id: id } } })
    },
    onSettled: () => refresh('cleanup'),
  })

  /** A preview changes nothing, so nothing is read again. */
  const previewCleanup = useMutation({
    mutation: async (input: { id: string; cleanup: Schemas['CleanupCreate'] }) =>
      body(
        await $api.POST('/v1/mailboxes/{mailbox_id}/cleanups', {
          params: { path: { mailbox_id: input.id } },
          body: input.cleanup,
        }),
      ),
  })

  // A proposal and a draft change nothing that the app reads, so nothing is read again.
  const proposeReply = useMutation({
    mutation: async (input: { id: string; note: string }) =>
      body(
        await $api.POST('/v1/messages/{message_id}/reply-proposals', {
          params: { path: { message_id: input.id } },
          body: input.note.trim() ? { note: input.note } : {},
        }),
      ),
  })

  const confirmCleanup = useMutation({
    mutation: async (id: string) =>
      body(await $api.POST('/v1/cleanups/{cleanup_id}/confirm', { params: { path: { cleanup_id: id } } })),
    onSettled: () => refresh('cleanup'),
  })

  const stopCleanup = useMutation({
    mutation: async (id: string) =>
      body(await $api.POST('/v1/cleanups/{cleanup_id}/stop', { params: { path: { cleanup_id: id } } })),
    onSettled: () => refresh('cleanup'),
  })

  const createDraft = useMutation({
    mutation: async (input: { id: string; text: string }) =>
      body(
        await $api.POST('/v1/messages/{message_id}/drafts', {
          params: { path: { message_id: input.id } },
          body: { text: input.text },
        }),
      ),
  })

  // A change of the rules changes proposals and groups of stored mail.
  const changedRules = () => refresh('rules', 'rule-suggestions', 'messages')

  const createRule = useMutation({
    mutation: async (input: Schemas['RuleCreate']) => body(await $api.POST('/v1/rules', { body: input })),
    onSettled: changedRules,
  })

  const updateRule = useMutation({
    mutation: async (input: { id: string; rule: Schemas['RuleInput'] }) =>
      body(
        await $api.PUT('/v1/rules/{rule_id}', {
          params: { path: { rule_id: input.id } },
          body: input.rule,
        }),
      ),
    onSettled: changedRules,
  })

  const deleteRule = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/rules/{rule_id}', { params: { path: { rule_id: id } } })
    },
    onSettled: changedRules,
  })

  const moveRule = useMutation({
    mutation: async (input: { id: string; index: number }) =>
      body(
        await $api.POST('/v1/rules/{rule_id}/move', {
          params: { path: { rule_id: input.id } },
          body: { index: input.index },
        }),
      ),
    onSettled: changedRules,
  })

  const switchRule = useMutation({
    mutation: async (input: { id: string; change: 'switch-on' | 'switch-off' | 'continue' }) =>
      body(
        await $api.POST(`/v1/rules/{rule_id}/${input.change}`, {
          params: { path: { rule_id: input.id } },
        }),
      ),
    onSettled: changedRules,
  })

  const createRuleRun = useMutation({
    mutation: async (input: { ruleId: string; mailboxId: string }) =>
      body(
        await $api.POST('/v1/rules/{rule_id}/runs', {
          params: { path: { rule_id: input.ruleId } },
          body: { mailbox_id: input.mailboxId },
        }),
      ),
    onSettled: () => refresh('cleanup'),
  })

  const changeRuleRun = useMutation({
    mutation: async (input: { id: string; change: 'confirm' | 'stop' | 'undo' }) =>
      body(
        await $api.POST(`/v1/rule-runs/{run_id}/${input.change}`, {
          params: { path: { run_id: input.id } },
        }),
      ),
    onSettled: () => refresh('cleanup', 'messages'),
  })

  const dismissSuggestion = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/rule-suggestions/{suggestion_id}/dismiss', {
        params: { path: { suggestion_id: id } },
      })
    },
    onSettled: () => refresh('rule-suggestions'),
  })

  const createFolder = useMutation({
    mutation: async (input: { mailboxId: string; folder: Schemas['FolderCreate'] }) =>
      body(
        await $api.POST('/v1/mailboxes/{mailbox_id}/folders', {
          params: { path: { mailbox_id: input.mailboxId } },
          body: input.folder,
        }),
      ),
    onSettled: () => refresh('folders'),
  })

  const createPushSubscription = useMutation({
    mutation: async (input: Schemas['PushSubscriptionCreate']) =>
      body(await $api.POST('/v1/push-subscriptions', { body: input })),
    onSettled: () => refresh('push'),
  })

  const deletePushSubscription = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/push-subscriptions/{subscription_id}', {
        params: { path: { subscription_id: id } },
      })
    },
    onSettled: () => refresh('push'),
  })

  return {
    createPushSubscription,
    deletePushSubscription,
    refresh,
    startScan,
    stopScan,
    previewCleanup,
    confirmCleanup,
    stopCleanup,
    proposeReply,
    createDraft,
    createRule,
    updateRule,
    deleteRule,
    moveRule,
    dismissSuggestion,
    switchRule,
    createRuleRun,
    changeRuleRun,
    undoActions,
    createFolder,
    updateMe,
    deleteMe,
    createMailbox,
    updateMailbox,
    deleteMailbox,
    syncMailbox,
    decide,
    actOnMessages,
    decideOne,
    actOnMessage,
  }
}
