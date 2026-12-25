// SPDX-License-Identifier: Elastic-2.0

/** Confirms or dismisses one proposal and says what happened. */
export function useDecide() {
  const { t } = useI18n()
  const notify = useNotify()
  const { decideOne } = useMutations()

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

  return { decide, busy: decideOne.isLoading }
}
