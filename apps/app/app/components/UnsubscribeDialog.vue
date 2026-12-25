<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import type { Sender } from '@mail-manager/api-client'

// Shows where a sender takes an unsubscription. mail-manager opens and sends nothing itself.
const props = defineProps<{ sender: Sender | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()

const query = useUnsubscribeQuery(() => props.sender?.id ?? '', open)
const web = computed(() => safeWebUrl(query.data.value?.web_url))
const mail = computed(() => safeMailUrl(query.data.value?.mail_url))
</script>

<template>
  <UiDialog v-model:open="open">
    <CustomDialogContent :close-label="t('dialog.close')" class="max-h-dvh overflow-y-auto sm:max-w-lg">
      <UiDialogHeader>
        <UiDialogTitle>{{ t('cleanup.unsubscribe.action') }}</UiDialogTitle>
        <UiDialogDescription>{{ t('cleanup.unsubscribe.text') }}</UiDialogDescription>
      </UiDialogHeader>
      <div class="flex min-w-0 flex-col gap-4 text-sm">
        <p class="break-all">
          <bdi>{{ sender?.sender_address }}</bdi>
        </p>
        <UiAlert v-if="query.error.value" variant="destructive" role="alert">
          <CircleAlert />
          <UiAlertDescription>{{ t(errorMessageKey(query.error.value)) }}</UiAlertDescription>
        </UiAlert>
        <div v-else-if="query.status.value === 'pending'" role="status">
          <span class="sr-only">{{ t('states.loading') }}</span>
          <UiSkeleton class="h-16" />
        </div>
        <p v-else-if="!web && !mail">{{ t('cleanup.unsubscribe.none') }}</p>
        <template v-else>
          <div v-if="web" class="flex flex-col items-start gap-2">
            <p class="break-all">
              <bdi>{{ web }}</bdi>
            </p>
            <UiButton as-child variant="outline" class="max-md:h-11">
              <a :href="web" target="_blank" rel="noopener noreferrer">
                {{ t('cleanup.unsubscribe.web') }}
                <span class="sr-only">{{ t('legal.newTab') }}</span>
              </a>
            </UiButton>
          </div>
          <div v-if="mail" class="flex flex-col items-start gap-2">
            <p class="break-all">
              <bdi>{{ mail }}</bdi>
            </p>
            <UiButton as-child variant="outline" class="max-md:h-11">
              <a :href="mail">{{ t('cleanup.unsubscribe.mail') }}</a>
            </UiButton>
          </div>
        </template>
      </div>
    </CustomDialogContent>
  </UiDialog>
</template>
