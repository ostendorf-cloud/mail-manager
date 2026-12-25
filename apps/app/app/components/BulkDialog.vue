<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { actionKinds } from '@mail-manager/api-client'

// Asks before an action on many messages and names how many and what happens to them.
const props = defineProps<{ plan: BulkPlan | null; group: string }>()
const emit = defineEmits<{ confirm: [] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()

// The keys are declared with messageKey, so that the i18n check can see them.
const titles = {
  undo: messageKey('undo.title'),
  confirm: messageKey('bulk.confirm.title'),
  archive: messageKey('bulk.archive.title'),
  move: messageKey('bulk.confirm.title'),
  mark_read: messageKey('bulk.markRead.title'),
}
const buttons = {
  undo: messageKey('undo.all'),
  confirm: messageKey('bulk.confirm.button'),
  archive: messageKey('bulk.archive.button'),
  move: messageKey('bulk.confirm.button'),
  mark_read: messageKey('bulk.markRead.button'),
}
const effects = {
  archive: messageKey('bulk.effect.archive'),
  move: messageKey('bulk.effect.move'),
  mark_read: messageKey('bulk.effect.mark_read'),
}

const count = computed(() => props.plan?.ids.length ?? 0)
const title = computed(() => t(titles[props.plan?.kind ?? 'confirm'], count.value))
const description = computed(() => {
  if (props.plan?.kind === 'undo') return t('undo.effect', count.value)
  return actionKinds
    .filter((kind) => (props.plan?.kinds[kind] ?? 0) > 0)
    .map((kind) => t(effects[kind], props.plan?.kinds[kind] ?? 0))
    .concat(t('bulk.group', { group: props.group }))
    .join(' ')
})
</script>

<template>
  <ConfirmDialog
    v-model:open="open"
    :title="title"
    :description="description"
    :confirm-label="t(buttons[plan?.kind ?? 'confirm'])"
    :destructive="false"
    @confirm="emit('confirm')"
  />
</template>
