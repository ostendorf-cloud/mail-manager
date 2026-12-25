// SPDX-License-Identifier: Elastic-2.0

import type { ActionKind } from '@mail-manager/api-client'

/** What a bulk action does, once its messages are counted. */
export interface BulkPlan {
  /** The action, or `confirm` for the proposals of a group. */
  kind: ActionKind | 'confirm'
  ids: string[]
  kinds: Partial<Record<ActionKind, number>>
}

/**
 * A bulk action in three steps: read every page and count, ask in a dialog that names the numbers,
 * then send in batches. The dialog confirms exactly the messages that were counted.
 */
export function useBulk() {
  const { t } = useI18n()
  const notify = useNotify()
  const { decide, actOnMessages, refresh } = useMutations()

  const busy = ref(false)
  const plan = ref<BulkPlan | null>(null)
  const open = ref(false)

  async function prepare(count: () => Promise<BulkPlan>, nothing: string) {
    if (busy.value) return
    busy.value = true
    try {
      const next = await count()
      if (next.ids.length === 0) {
        notify.success(nothing)
        refresh('messages')
        return
      }
      plan.value = next
      open.value = true
    } catch (error) {
      notify.failure(error)
    } finally {
      busy.value = false
    }
  }

  async function run() {
    const current = plan.value
    if (!current) return
    busy.value = true
    const { kind, ids } = current
    const outcome = await sendBatches(ids, (batch) =>
      kind === 'confirm' ? decide('confirm', batch) : actOnMessages(kind, batch),
    )
    refresh('messages')
    busy.value = false
    if (outcome.confirmed > 0) notify.success(t('bulk.done', outcome.confirmed))
    for (const [code, count] of Object.entries(outcome.refused)) {
      notify.problem(t(resultMessageKeys[code as keyof typeof resultMessageKeys], count))
    }
    if (outcome.unsent > 0) {
      notify.problem(t('bulk.unsent', outcome.unsent))
      notify.failure(outcome.error)
    }
  }

  return { busy, plan, open, prepare, run }
}
