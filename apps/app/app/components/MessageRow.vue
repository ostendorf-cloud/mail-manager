<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Message } from '@mail-manager/api-client'

// One message of a list. Sender, subject and summary come from a mail or a model, so they are
// text: no markup is read and no address becomes a link.
defineProps<{ message: Message; busy?: boolean }>()
const emit = defineEmits<{ confirm: [id: string]; dismiss: [id: string]; undo: [id: string] }>()
const { t } = useI18n()
const localePath = useLocalePath()
const { time } = useFormat()
</script>

<template>
  <li class="flex min-w-0 flex-col gap-1.5 py-3">
    <div class="flex items-baseline justify-between gap-3 text-sm">
      <p class="min-w-0 truncate text-muted-foreground">
        <bdi>{{ message.sender_name || message.sender_address }}</bdi>
      </p>
      <p class="shrink-0 text-muted-foreground">
        <span v-if="!message.seen" class="mr-2 font-medium text-foreground">{{ t('message.unread') }}</span>
        <time :datetime="message.received_at">{{ time(message.received_at) }}</time>
      </p>
    </div>
    <h3 :class="['min-w-0 text-base break-words', message.seen ? 'font-normal' : 'font-semibold']">
      <NuxtLink
        :to="localePath(`/messages/${message.id}`)"
        class="inline-block rounded-sm py-0.5 underline-offset-4 hover:underline focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
      >
        <bdi>{{ message.subject || t('message.noSubject') }}</bdi>
      </NuxtLink>
    </h3>
    <p v-if="message.summary" class="text-sm break-words">
      <bdi>{{ message.summary }}</bdi>
    </p>
    <p v-else-if="message.state === 'pending'" class="text-sm text-muted-foreground">
      {{ t('message.pending') }}
    </p>
    <p v-else-if="message.state === 'failed'" class="text-sm text-muted-foreground">
      {{ t('message.summaryFailed') }}
    </p>
    <RuleMark :message="message" />
    <ActionStatus
      v-if="message.action"
      :action="message.action"
      :subject="message.subject || t('message.noSubject')"
      :busy="busy"
      @confirm="emit('confirm', message.action.id)"
      @dismiss="emit('dismiss', message.action.id)"
      @undo="emit('undo', message.action.id)"
    />
  </li>
</template>
