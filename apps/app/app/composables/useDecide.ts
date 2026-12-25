// SPDX-License-Identifier: Elastic-2.0

/** Confirms or dismisses one proposal and says what happened. */
export function useDecide() {
  const { t } = useI18n()
  const notify = useNotify()
  const { decideOne, undoActions, refresh } = useMutations()

  async function decide(decision: 'confirm' | 'dismiss', id: string) {
    try {
      const outcome = await decideOne.mutateAsync({ decision, id })
      const result = outcome?.result ?? 'not_found'
      if (result === 'confirmed') notify.success(t('message.proposal.confirmed'))
      else if (result === 'dismissed') notify.success(t('message.proposal.dismissed'))
      else if (result !== 'undo_requested') notify.problem(t(resultMessageKeys[result], 1))
    } catch (error) {
      notify.failure(error)
    }
  }

  const undoing = ref(false)

  /** Asks the server to put one mail back that a rule changed by itself. */
  async function undo(id: string) {
    undoing.value = true
    try {
      const result = (await undoActions([id]))[0]?.result ?? 'not_found'
      if (result === 'undo_requested') notify.success(t('undo.requested', 1))
      else notify.problem(t(result === 'not_found' ? 'bulk.refused.notFound' : 'undo.notOpen', 1))
    } catch (error) {
      notify.failure(error)
    } finally {
      refresh('messages')
      undoing.value = false
    }
  }

  return { decide, undo, busy: computed(() => decideOne.isLoading.value || undoing.value) }
}
