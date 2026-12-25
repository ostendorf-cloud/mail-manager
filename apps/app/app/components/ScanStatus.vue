<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, RefreshCw } from '@lucide/vue'
import type { Mailbox } from '@mail-manager/api-client'

// The state of the scan of one mailbox: never read, reading, failed or read at a time.
const props = defineProps<{ mailbox: Mailbox }>()
const { t } = useI18n()
const { dateTime, number } = useFormat()
const notify = useNotify()
const { startScan, stopScan } = useMutations()

const query = useScanQuery(() => props.mailbox.id)
const finished = computed(() => query.data.value?.finished)
const current = computed(() => query.data.value?.current)
const running = computed(() => current.value?.state === 'running')
const percent = computed(() => {
  const scan = current.value
  return scan?.total_count ? Math.round((scan.read_count / scan.total_count) * 100) : 0
})
const unusable = computed(() => props.mailbox.state !== 'active' || startScan.isLoading.value)

async function start() {
  try {
    await startScan.mutateAsync(props.mailbox.id)
  } catch (error) {
    notify.failure(error)
  }
}

async function stop() {
  try {
    await stopScan.mutateAsync(props.mailbox.id)
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <section class="flex flex-col gap-3" :aria-label="t('cleanup.scan.label')">
    <div v-if="query.status.value === 'pending'" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-16" />
    </div>
    <UiAlert v-else-if="query.error.value" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertDescription>
        <p>{{ t(errorMessageKey(query.error.value)) }}</p>
        <UiButton variant="outline" size="sm" class="mt-3" @click="query.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <UiEmpty v-else-if="!finished && !current" class="border border-dashed">
      <UiEmptyHeader>
        <UiEmptyTitle>{{ t('cleanup.scan.empty.title') }}</UiEmptyTitle>
        <UiEmptyDescription>{{ t('cleanup.scan.empty.text') }}</UiEmptyDescription>
      </UiEmptyHeader>
      <UiEmptyContent>
        <UiButton class="max-md:h-11" :disabled="unusable" @click="start">
          <RefreshCw aria-hidden="true" />
          {{ t('cleanup.scan.start') }}
        </UiButton>
      </UiEmptyContent>
    </UiEmpty>
    <template v-else>
      <p v-if="finished?.finished_at" class="text-sm">
        {{ t('cleanup.scan.finished', { time: dateTime(finished.finished_at) }) }}
      </p>
      <UiAlert v-if="current?.state === 'failed'" variant="destructive" role="alert">
        <CircleAlert />
        <UiAlertTitle>{{ t('cleanup.scan.failed') }}</UiAlertTitle>
        <UiAlertDescription>{{ t(codeMessageKey(current.error_code ?? '')) }}</UiAlertDescription>
      </UiAlert>
      <div v-if="running && current" class="flex flex-col gap-2">
        <p class="text-sm">
          {{
            t('cleanup.scan.progress', {
              done: number(current.read_count),
              total: number(current.total_count),
            })
          }}
        </p>
        <UiProgress :model-value="percent" :aria-label="t('cleanup.scan.running')" />
      </div>
      <div>
        <UiButton v-if="running" variant="outline" size="sm" class="max-md:h-11" @click="stop">
          {{ t('cleanup.scan.stop') }}
        </UiButton>
        <UiButton v-else variant="outline" size="sm" class="max-md:h-11" :disabled="unusable" @click="start">
          <RefreshCw aria-hidden="true" />
          {{ t('cleanup.scan.start') }}
        </UiButton>
      </div>
    </template>
  </section>
</template>
