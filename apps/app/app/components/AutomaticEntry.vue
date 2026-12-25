<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Undo2 } from '@lucide/vue'
import type { DayAutomatic, Mailbox, Rule } from '@mail-manager/api-client'

// One rule of a day: how many mails it changed, their list on request and one undo for all.
const props = defineProps<{
  date: string
  entry: DayAutomatic
  by: string
  name: string
  rule?: Rule
  mailboxes: Mailbox[]
}>()
const { t } = useI18n()
const read = useMessagePageReader()
const bulk = useBulk()
const shown = ref(false)

function undoAll() {
  const { date, by } = props
  void bulk.prepare(async () => {
    const messages = await walkPages((cursor) => read(date, { automatic_by: by }, batchSize, cursor))
    return { kind: 'undo', ids: undoable(messages), kinds: {} }
  }, t('automatic.undoneAll'))
}
</script>

<template>
  <li class="flex min-w-0 flex-col gap-3 rounded-lg border p-3">
    <h3 class="text-sm font-semibold">{{ name }}</h3>
    <RuleText v-if="rule" :rule="rule" :mailboxes="mailboxes" />
    <p class="text-sm">
      {{ t('automatic.done', entry.done) }}
      <span v-if="entry.failed > 0" class="ml-2 text-destructive">
        {{ t('automatic.failed', entry.failed) }}
      </span>
    </p>
    <div class="flex flex-wrap gap-2">
      <UiButton
        size="sm"
        variant="outline"
        class="max-md:h-11"
        :aria-expanded="shown"
        @click="shown = !shown"
      >
        {{ shown ? t('automatic.hide') : t('automatic.show') }}
        <span class="sr-only">{{ name }}</span>
      </UiButton>
      <UiButton
        v-if="entry.undoable > 0"
        size="sm"
        variant="outline"
        class="max-md:h-11"
        :disabled="bulk.busy.value"
        @click="undoAll"
      >
        <Undo2 aria-hidden="true" />
        {{ t('undo.all') }}
        <span class="sr-only">{{ name }}</span>
      </UiButton>
    </div>
    <p v-if="bulk.busy.value" role="status" class="text-sm text-muted-foreground">{{ t('bulk.working') }}</p>
    <MessageList v-if="shown" :date="date" :filter="{ automatic_by: by }" :label="name" />
    <BulkDialog v-model:open="bulk.open.value" :plan="bulk.plan.value" :group="name" @confirm="bulk.run" />
  </li>
</template>
