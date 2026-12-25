<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import type { Cleanup } from '@mail-manager/api-client'

// The running and the last cleanups of a mailbox.
const props = defineProps<{ mailboxId: string }>()
const { t } = useI18n()
const { calendarDate, dateTime, number } = useFormat()
const notify = useNotify()
const { stopCleanup } = useMutations()

const query = useCleanupsQuery(() => props.mailboxId)
const items = computed(() => query.data.value ?? [])
const percent = (cleanup: Cleanup) => Math.round((cleanup.processed_count / cleanup.total_count) * 100)

async function stop(cleanup: Cleanup) {
  try {
    await stopCleanup.mutateAsync(cleanup.id)
    notify.success(t('cleanup.stopped'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <UiAlert v-if="query.error.value" variant="destructive" role="alert">
    <CircleAlert />
    <UiAlertDescription>
      <p>{{ t(errorMessageKey(query.error.value)) }}</p>
      <UiButton variant="outline" size="sm" class="mt-3" @click="query.refetch()">
        {{ t('states.error.retry') }}
      </UiButton>
    </UiAlertDescription>
  </UiAlert>
  <section v-if="items.length" class="flex flex-col gap-3" aria-labelledby="cleanup-list">
    <h2 id="cleanup-list" class="font-semibold">{{ t('cleanup.list.title') }}</h2>
    <ul class="flex flex-col divide-y rounded-lg border">
      <li v-for="cleanup in items" :key="cleanup.id" class="flex flex-col gap-2 p-3 text-sm">
        <p class="font-medium">
          {{ t(`cleanup.kind.${cleanup.kind}`) }}
        </p>
        <dl class="grid grid-cols-[auto_1fr] gap-x-3 text-muted-foreground">
          <template v-if="cleanup.sender_address">
            <dt>{{ t('message.from') }}</dt>
            <dd class="break-all">
              <bdi>{{ cleanup.sender_address }}</bdi>
            </dd>
          </template>
          <template v-if="cleanup.older_than">
            <dt>{{ t('cleanup.dialog.olderThan') }}</dt>
            <dd>{{ calendarDate(cleanup.older_than) }}</dd>
          </template>
          <dt>{{ t('message.status') }}</dt>
          <dd>{{ t(`cleanup.state.${cleanup.state}`) }}</dd>
        </dl>
        <p>
          {{
            t('cleanup.list.progress', {
              done: number(cleanup.processed_count),
              total: number(cleanup.total_count),
            })
          }}
        </p>
        <p v-if="cleanup.skipped_count">
          {{ t('cleanup.list.skipped', cleanup.skipped_count) }}
        </p>
        <p v-if="cleanup.finished_at" class="text-muted-foreground">{{ dateTime(cleanup.finished_at) }}</p>
        <p v-if="cleanup.error_code" class="text-destructive">
          {{ t(codeMessageKey(cleanup.error_code)) }}
        </p>
        <template v-if="cleanup.state === 'running'">
          <UiProgress :model-value="percent(cleanup)" :aria-label="t(`cleanup.kind.${cleanup.kind}`)" />
          <div>
            <UiButton variant="outline" size="sm" class="max-md:h-11" @click="stop(cleanup)">
              {{ t('cleanup.stop') }}
            </UiButton>
          </div>
        </template>
      </li>
    </ul>
  </section>
</template>
