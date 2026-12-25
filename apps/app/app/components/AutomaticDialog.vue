<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Rule } from '@mail-manager/api-client'

// Asks before a rule is let to act by itself, and shows what it would have done lately.
const props = defineProps<{ rule: Rule | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { switchRule } = useMutations()
const effect = useRuleEffectQuery(() => props.rule?.id ?? '', open)

async function submit() {
  if (!props.rule) return
  try {
    await switchRule.mutateAsync({ id: props.rule.id, change: 'switch-on' })
    open.value = false
    notify.success(t('rules.automatic.switchedOn'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('rules.automatic.title')"
    :description="t('rules.automatic.text')"
    :submit-label="t('rules.automatic.confirm')"
    :busy="switchRule.isLoading.value || !effect.data.value"
    :failure="effect.error.value"
    @submit="submit"
  >
    <p class="text-sm font-medium">{{ t('rules.automatic.forged') }}</p>
    <div v-if="!effect.data.value && !effect.error.value" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-24" />
    </div>
    <template v-else-if="effect.data.value">
      <p class="text-sm">{{ t('rules.automatic.matches', effect.data.value.matches) }}</p>
      <!-- The list scrolls, so the keyboard reaches it. -->
      <ul
        v-if="effect.data.value.items.length > 0"
        class="flex max-h-64 flex-col divide-y overflow-y-auto rounded-lg border text-sm"
        :aria-label="t('rules.automatic.sample')"
        tabindex="0"
      >
        <li v-for="message in effect.data.value.items" :key="message.id" class="p-2 break-words">
          <bdi class="text-muted-foreground">{{ message.sender_name || message.sender_address }}</bdi>
          {{ ' ' }}
          <bdi>{{ message.subject || t('message.noSubject') }}</bdi>
        </li>
      </ul>
    </template>
  </FormDialog>
</template>
