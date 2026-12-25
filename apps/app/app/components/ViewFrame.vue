<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, RefreshCw } from '@lucide/vue'

// The frame every view has: a title and the four states. Loading is a skeleton, empty names the
// next step, an error offers a retry, content is the slot. An error next to content that is
// already there shows above the content.
const props = defineProps<{
  title: string
  description?: string
  status: ViewStatus
  error?: unknown
  emptyTitle: string
  emptyText: string
}>()

const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()

const errorText = computed(() => t(errorMessageKey(props.error)))
</script>

<template>
  <section class="flex flex-col gap-6" :aria-busy="status === 'loading'">
    <header class="flex flex-wrap items-end justify-between gap-4">
      <div class="flex max-w-2xl flex-col gap-1">
        <h1 tabindex="-1" class="text-xl font-semibold outline-none">{{ title }}</h1>
        <p v-if="description" class="text-sm text-muted-foreground">{{ description }}</p>
      </div>
      <div class="flex flex-wrap items-end gap-3">
        <slot name="filters" />
      </div>
    </header>

    <div v-if="status === 'loading'" role="status" class="flex flex-col gap-3">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton v-for="n in 3" :key="n" class="h-16" />
    </div>

    <UiAlert v-else-if="status === 'error'" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertTitle>{{ t('states.error.title') }}</UiAlertTitle>
      <UiAlertDescription>
        <p>{{ errorText }}</p>
        <UiButton variant="outline" size="sm" class="mt-3" @click="emit('retry')">
          <RefreshCw />
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>

    <UiEmpty v-else-if="status === 'empty'" class="border border-dashed">
      <UiEmptyHeader>
        <UiEmptyTitle>{{ emptyTitle }}</UiEmptyTitle>
        <UiEmptyDescription>{{ emptyText }}</UiEmptyDescription>
      </UiEmptyHeader>
      <UiEmptyContent v-if="$slots['empty-action']">
        <slot name="empty-action" />
      </UiEmptyContent>
    </UiEmpty>

    <template v-else>
      <UiAlert v-if="error" variant="destructive" role="alert">
        <CircleAlert />
        <UiAlertDescription>
          <p>{{ errorText }}</p>
          <UiButton variant="outline" size="sm" class="mt-3" @click="emit('retry')">
            {{ t('states.error.retry') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>
      <slot />
    </template>
    <!-- Dialogs of the view. They are always there: a button in the empty state opens one too. -->
    <slot name="dialogs" />
  </section>
</template>
