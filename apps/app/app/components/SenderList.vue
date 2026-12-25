<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import type { Sender } from '@mail-manager/api-client'

// Who fills the inbox, the sender with the most mails first.
const props = defineProps<{ mailboxId: string }>()
const emit = defineEmits<{ clean: [sender: Sender]; unsubscribe: [sender: Sender] }>()
const { t } = useI18n()
const { date, number } = useFormat()

const query = useSendersQuery(() => props.mailboxId)
const senders = computed(() => query.data.value?.pages.flatMap((page) => page.items) ?? [])
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="senders">
    <h2 id="senders" class="font-semibold">{{ t('cleanup.senders.title') }}</h2>
    <div v-if="query.status.value === 'pending'" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-32" />
    </div>
    <UiAlert v-if="query.error.value" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertDescription>
        <p>{{ t(errorMessageKey(query.error.value)) }}</p>
        <UiButton variant="outline" size="sm" class="mt-3" @click="query.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <p v-if="query.status.value === 'success' && !senders.length" class="text-sm text-muted-foreground">
      {{ t('cleanup.senders.empty') }}
    </p>
    <ul v-if="senders.length" class="flex flex-col divide-y rounded-lg border" aria-labelledby="senders">
      <li v-for="sender in senders" :key="sender.id" class="flex flex-col gap-2 p-3 text-sm">
        <div class="flex min-w-0 flex-col">
          <span class="font-medium break-words">
            <bdi>{{ sender.sender_name || sender.sender_address }}</bdi>
          </span>
          <span class="break-all text-muted-foreground">
            <bdi>{{ sender.sender_address }}</bdi>
          </span>
        </div>
        <p class="flex flex-wrap gap-x-4">
          <span>{{ t('cleanup.senders.count', { count: number(sender.total) }, sender.total) }}</span>
          <span>{{ t('day.list.unread', { number: number(sender.unread) }) }}</span>
          <span>{{ t('cleanup.senders.oldest', { date: date(sender.oldest) }) }}</span>
          <span>{{ t('cleanup.senders.newest', { date: date(sender.newest) }) }}</span>
        </p>
        <div class="flex flex-wrap gap-2">
          <UiButton size="sm" variant="outline" class="max-md:h-11" @click="emit('clean', sender)">
            {{ t('nav.cleanup') }}
            <span class="sr-only">{{ sender.sender_address }}</span>
          </UiButton>
          <UiButton
            v-if="sender.unsubscribable"
            size="sm"
            variant="ghost"
            class="max-md:h-11"
            @click="emit('unsubscribe', sender)"
          >
            {{ t('cleanup.unsubscribe.action') }}
            <span class="sr-only">{{ sender.sender_address }}</span>
          </UiButton>
        </div>
      </li>
    </ul>
    <div v-if="query.hasNextPage.value">
      <UiButton
        variant="outline"
        size="sm"
        class="max-md:h-11"
        :disabled="query.isLoading.value"
        @click="query.loadNextPage()"
      >
        {{ t('day.group.loadMore') }}
      </UiButton>
    </div>
  </section>
</template>
