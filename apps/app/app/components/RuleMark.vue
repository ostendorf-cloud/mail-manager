<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ListFilter } from '@lucide/vue'
import type { Message } from '@mail-manager/api-client'

// Says that a rule decided about a mail. A rule that is gone has no link.
const props = defineProps<{ message: Message }>()
const { t } = useI18n()
const localePath = useLocalePath()

const byRule = computed(
  () =>
    !!props.message.rule_id ||
    props.message.state === 'ruled' ||
    props.message.action?.proposed_by === 'rule',
)
</script>

<template>
  <p v-if="byRule" class="flex items-center gap-2 text-sm text-muted-foreground">
    <ListFilter class="size-4 shrink-0" aria-hidden="true" />
    <NuxtLink
      v-if="message.rule_id"
      :to="localePath({ path: '/rules', query: { rule: message.rule_id } })"
      class="inline-flex min-h-6 items-center underline underline-offset-4"
    >
      {{ t('rules.decided') }}
    </NuxtLink>
    <span v-else>{{ t('rules.decided') }}</span>
  </p>
</template>
