// SPDX-License-Identifier: Elastic-2.0

export type ViewStatus = 'loading' | 'error' | 'empty' | 'content'

/**
 * Picks one of the four states of a view. A failed refresh keeps the content that is there: the
 * view stays content and the frame shows the error.
 */
export function pickViewStatus(status: 'pending' | 'error' | 'success', count: number): ViewStatus {
  if (status === 'pending') return 'loading'
  if (count > 0) return 'content'
  return status === 'error' ? 'error' : 'empty'
}

export function useViewState(
  query: { status: Ref<'pending' | 'error' | 'success'> },
  count: MaybeRefOrGetter<number>,
) {
  return computed(() => pickViewStatus(query.status.value, toValue(count)))
}
