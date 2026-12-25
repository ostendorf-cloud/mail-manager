<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, FileText } from '@lucide/vue'

// The text of a mail, read on request. It is shown as text: no markup is read and no address
// becomes a link.
const props = defineProps<{ messageId: string }>()
const { t } = useI18n()
const wanted = ref(false)
const query = useContentQuery(() => props.messageId, wanted)
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="content-title">
    <h2 id="content-title" class="font-semibold">{{ t('message.content.title') }}</h2>
    <div v-if="!wanted">
      <UiButton variant="outline" class="max-md:h-11" @click="wanted = true">
        <FileText aria-hidden="true" />
        {{ t('message.content.show') }}
      </UiButton>
    </div>
    <div v-else-if="query.error.value" class="flex flex-col gap-3">
      <UiAlert variant="destructive" role="alert">
        <CircleAlert />
        <UiAlertDescription>{{ t(errorMessageKey(query.error.value)) }}</UiAlertDescription>
      </UiAlert>
      <div>
        <UiButton variant="outline" size="sm" class="max-md:h-11" @click="query.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </div>
    </div>
    <div v-else-if="!query.data.value" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-32" />
    </div>
    <template v-else>
      <p v-if="query.data.value.text === ''" class="text-sm text-muted-foreground">
        {{ t('message.content.empty') }}
      </p>
      <pre
        v-else
        dir="auto"
        class="rounded-lg border p-3 font-sans text-sm break-words whitespace-pre-wrap"
        >{{ query.data.value.text }}</pre>
      <p v-if="query.data.value.truncated" class="text-sm text-muted-foreground">
        {{ t('message.content.truncated') }}
      </p>
    </template>
  </section>
</template>
