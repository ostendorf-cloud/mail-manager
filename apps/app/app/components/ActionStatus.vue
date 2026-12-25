<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Check, CircleAlert, Clock, MinusCircle, Undo2, X } from '@lucide/vue'
import type { Action } from '@mail-manager/api-client'

// The action of a message: a proposal with its two buttons, or what became of a decision or of what a
// rule did by itself, which can be undone.
const props = defineProps<{ action: Action; subject: string; busy?: boolean }>()
const emit = defineEmits<{ confirm: []; dismiss: []; undo: [] }>()
const { t } = useI18n()

const icons = {
  proposed: Clock,
  confirmed: Clock,
  done: Check,
  failed: CircleAlert,
  dismissed: X,
  obsolete: MinusCircle,
}
const what = computed(() => {
  const kind =
    props.action.kind === 'move'
      ? t('actionKind.move', { folder: props.action.target_folder ?? '' })
      : t(`actionKind.${props.action.kind}`)
  return props.action.also_mark_read ? t('message.alsoMarkRead', { action: kind }) : kind
})
const failure = computed(() => {
  if (props.action.state === 'failed') return t(codeMessageKey(props.action.error_code ?? ''))
  return props.action.undo_state === 'failed' ? t(undoMessageKey(props.action.undo_error_code ?? '')) : ''
})
const undoable = computed(
  () =>
    props.action.automatic &&
    props.action.state === 'done' &&
    (!props.action.undo_state || props.action.undo_state === 'failed'),
)
</script>

<template>
  <div v-if="action.state === 'proposed'" class="flex flex-wrap items-center gap-x-3 gap-y-2">
    <p class="text-sm">
      <span class="text-muted-foreground">{{ t('message.proposal.label') }}</span>
      {{ ' ' }}
      <bdi class="font-medium break-all">{{ what }}</bdi>
    </p>
    <div class="flex gap-2">
      <UiButton
        size="sm"
        class="max-md:h-11"
        :disabled="busy"
        :aria-label="t('message.proposal.confirmNamed', { subject })"
        @click="emit('confirm')"
      >
        <Check aria-hidden="true" />
        {{ t('message.proposal.confirm') }}
      </UiButton>
      <UiButton
        size="sm"
        variant="outline"
        class="max-md:h-11"
        :disabled="busy"
        :aria-label="t('message.proposal.dismissNamed', { subject })"
        @click="emit('dismiss')"
      >
        <X aria-hidden="true" />
        {{ t('message.proposal.dismiss') }}
      </UiButton>
    </div>
  </div>
  <div v-else class="flex flex-wrap items-start gap-2 text-sm">
    <component :is="icons[action.state]" class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
    <p class="min-w-0">
      <bdi class="break-all">{{ what }}</bdi>
      {{ ' ' }}
      <span class="text-muted-foreground">({{ t(`actionState.${action.state}`) }})</span>
      <span v-if="action.automatic" class="block text-muted-foreground">{{ t('undo.byRule') }}</span>
      <span v-if="action.undo_state" class="block">{{ t(`undo.state.${action.undo_state}`) }}</span>
      <span v-if="failure" class="block text-destructive">{{ failure }}</span>
    </p>
    <UiButton
      v-if="undoable"
      size="sm"
      variant="outline"
      class="shrink-0 max-md:h-11"
      :disabled="busy"
      :aria-label="t('undo.named', { subject })"
      @click="emit('undo')"
    >
      <Undo2 aria-hidden="true" />
      {{ t('undo.action') }}
    </UiButton>
  </div>
</template>
