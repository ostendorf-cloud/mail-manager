<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A dialog that asks before something that cannot be taken back, and names what is lost.
// It closes itself when the person chooses. The parent sends the request.
withDefaults(
  defineProps<{ title: string; description: string; confirmLabel: string; destructive?: boolean }>(),
  { destructive: true },
)
const emit = defineEmits<{ confirm: [] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()

// The parent hears the choice before the dialog closes, so that it still knows what it is about.
function confirm() {
  emit('confirm')
  open.value = false
}
</script>

<template>
  <UiAlertDialog v-model:open="open">
    <UiAlertDialogContent class="max-h-dvh overflow-y-auto">
      <UiAlertDialogHeader>
        <UiAlertDialogTitle>{{ title }}</UiAlertDialogTitle>
        <UiAlertDialogDescription>{{ description }}</UiAlertDialogDescription>
      </UiAlertDialogHeader>
      <!-- What the choice is about, such as a sample. -->
      <slot />
      <UiAlertDialogFooter>
        <UiAlertDialogCancel>{{ t('dialog.cancel') }}</UiAlertDialogCancel>
        <UiButton :variant="destructive ? 'destructive' : 'default'" @click="confirm">
          {{ confirmLabel }}
        </UiButton>
      </UiAlertDialogFooter>
    </UiAlertDialogContent>
  </UiAlertDialog>
</template>
