<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Mailbox, RuleInput } from '@mail-manager/api-client'

// A rule in words. Its values come from mails or from the person, so they are text.
const props = defineProps<{ rule: RuleInput; mailboxes: Mailbox[] }>()
const { t } = useI18n()

const conditions = computed(() =>
  ruleConditions(props.rule).map((condition) => ({
    ...condition,
    value: condition.name === 'github_kind' ? t(`rules.kind.${condition.value}`) : condition.value,
  })),
)
const action = computed(() => {
  const kind =
    props.rule.action === 'move'
      ? t('actionKind.move', { folder: props.rule.target_folder ?? '' })
      : t(`rules.action.${props.rule.action}`)
  return props.rule.also_mark_read ? t('message.alsoMarkRead', { action: kind }) : kind
})
const mailbox = computed(() =>
  props.rule.mailbox_id
    ? (props.mailboxes.find((box) => box.id === props.rule.mailbox_id)?.name ?? '')
    : t('rules.anyMailbox'),
)
</script>

<template>
  <dl class="grid min-w-0 gap-x-4 gap-y-1 text-sm sm:grid-cols-[10rem_minmax(0,1fr)]">
    <template v-for="condition in conditions" :key="condition.name">
      <dt class="text-muted-foreground">{{ t(condition.labelKey) }}</dt>
      <dd class="break-all">
        <bdi>{{ condition.value }}</bdi>
      </dd>
    </template>
    <dt class="text-muted-foreground">{{ t('rules.then') }}</dt>
    <dd class="font-medium break-all">
      <bdi>{{ action }}</bdi>
    </dd>
    <template v-if="rule.notify">
      <dt class="text-muted-foreground">{{ t('rules.notification') }}</dt>
      <dd>{{ t('rules.form.notify') }}</dd>
    </template>
    <dt class="text-muted-foreground">{{ t('message.group') }}</dt>
    <dd>{{ t(`group.${rule.category}`) }}</dd>
    <dt class="text-muted-foreground">{{ t('message.mailbox') }}</dt>
    <dd class="break-words">
      <bdi>{{ mailbox }}</bdi>
    </dd>
  </dl>
</template>
