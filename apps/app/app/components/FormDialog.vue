<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'

// A dialog with a form: title, text, the message of a failed request, the fields and the buttons.
// The parent owns the values and sends the request. Input stays when the request fails.
const props = withDefaults(
  defineProps<{
    title: string
    description: string
    submitLabel: string
    busy?: boolean
    failure?: unknown
  }>(),
  { busy: false, failure: undefined },
)
const emit = defineEmits<{ submit: [] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const formId = useId()

const failureText = computed(() => (props.failure ? t(errorMessageKey(props.failure)) : ''))

function submit() {
  emit('submit')
  // A field that the parent marks as wrong gets the focus.
  void nextTick(() => document.querySelector<HTMLElement>(`[id="${formId}"] [aria-invalid="true"]`)?.focus())
}
</script>

<template>
  <UiDialog v-model:open="open">
    <CustomDialogContent :close-label="t('dialog.close')" class="max-h-dvh overflow-y-auto sm:max-w-lg">
      <UiDialogHeader>
        <UiDialogTitle>{{ title }}</UiDialogTitle>
        <UiDialogDescription>{{ description }}</UiDialogDescription>
      </UiDialogHeader>
      <form :id="formId" novalidate class="flex min-w-0 flex-col gap-4" @submit.prevent="submit">
        <UiAlert v-if="failureText" variant="destructive" role="alert">
          <CircleAlert />
          <UiAlertDescription>{{ failureText }}</UiAlertDescription>
        </UiAlert>
        <slot />
      </form>
      <CustomDialogFooter :close-label="t('dialog.cancel')">
        <UiButton type="submit" :form="formId" :disabled="busy">{{ submitLabel }}</UiButton>
      </CustomDialogFooter>
    </CustomDialogContent>
  </UiDialog>
</template>
