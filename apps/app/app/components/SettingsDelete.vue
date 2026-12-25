<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Trash2 } from '@lucide/vue'

const { t } = useI18n()
const session = useSessionStore()
const localePath = useLocalePath()
const notify = useNotify()
const { deleteMe } = useMutations()
const asking = ref(false)

async function remove() {
  try {
    await deleteMe.mutateAsync()
    await endSubscription()
    session.clear()
    await navigateTo(localePath('/sign-in'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.delete.title') }}</h2>
      <UiCardDescription>{{ t('settings.delete.text') }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent>
      <UiButton
        variant="destructive"
        class="max-md:h-11"
        :disabled="deleteMe.isLoading.value"
        @click="asking = true"
      >
        <Trash2 aria-hidden="true" />
        {{ t('settings.delete.action') }}
      </UiButton>
      <ConfirmDialog
        v-model:open="asking"
        :title="t('settings.delete.confirmTitle')"
        :description="t('settings.delete.text')"
        :confirm-label="t('settings.delete.action')"
        @confirm="remove"
      />
    </UiCardContent>
  </UiCard>
</template>
