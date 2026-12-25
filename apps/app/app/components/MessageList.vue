<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'

// The messages of a group or a list, one page after the other.
const props = defineProps<{ date: string; filter: MessageFilter; label: string }>()
const { t } = useI18n()
const { decide, undo, busy } = useDecide()
const query = useMessagesQuery(
  () => props.date,
  () => props.filter,
)

const messages = computed(() => {
  const items = query.data.value?.pages.flatMap((page) => page.items) ?? []
  return [...new Map(items.map((item) => [item.id, item])).values()]
})
// A failed page shows its error below the pages that are there, and the button tries the same page.
const loadingMore = ref(false)
async function loadMore() {
  loadingMore.value = true
  try {
    await query.loadNextPage()
  } finally {
    loadingMore.value = false
  }
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div v-if="query.status.value === 'pending'" role="status" class="flex flex-col gap-3">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton v-for="n in 2" :key="n" class="h-20" />
    </div>
    <ul v-if="messages.length > 0" :aria-label="label" class="divide-y">
      <MessageRow
        v-for="message in messages"
        :key="message.id"
        :message="message"
        :busy="busy"
        @confirm="(id) => decide('confirm', id)"
        @dismiss="(id) => decide('dismiss', id)"
        @undo="undo"
      />
    </ul>
    <p v-else-if="query.status.value === 'success'" class="text-sm text-muted-foreground">
      {{ t('day.group.empty') }}
    </p>
    <UiAlert v-if="query.error.value" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertDescription>
        <p>{{ t(errorMessageKey(query.error.value)) }}</p>
        <UiButton variant="outline" size="sm" class="mt-3" @click="query.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <div v-if="query.hasNextPage.value">
      <UiButton variant="outline" class="max-md:h-11" :disabled="loadingMore" @click="loadMore">
        {{ t('day.group.loadMore') }}
        <span class="sr-only">{{ label }}</span>
      </UiButton>
    </div>
  </div>
</template>
