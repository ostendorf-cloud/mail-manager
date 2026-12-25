<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Archive, CheckCheck, ChevronRight, MailOpen } from '@lucide/vue'
import type { ActionKind, DayList } from '@mail-manager/api-client'

// The automatic messages of one mailing list, collapsed until the person opens them.
const props = defineProps<{ date: string; list: DayList }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const { number } = useFormat()
const read = useMessagePageReader()
const bulk = useBulk()
const id = useId()

/** The action for all messages of the list that are still in the inbox. */
function start(kind: Extract<ActionKind, 'archive' | 'mark_read'>) {
  const { date, list } = props
  void bulk.prepare(async () => {
    const messages = await walkPages((cursor) => read(date, { list_id: list.list_id }, batchSize, cursor))
    const ids = messages.filter((message) => message.in_inbox).map((message) => message.id)
    return { kind, ids, kinds: { [kind]: ids.length } }
  }, t('bulk.nothingInInbox'))
}

function confirmAll() {
  const { date, list } = props
  void bulk.prepare(async () => {
    const messages = await walkPages((cursor) => read(date, { list_id: list.list_id }, batchSize, cursor))
    return { kind: 'confirm', ...openProposals(messages) }
  }, t('bulk.nothingOpen'))
}
</script>

<template>
  <li class="rounded-lg border">
    <div class="flex flex-wrap items-center gap-2 p-2">
      <h3 class="min-w-0 flex-1 basis-56 text-base">
        <button
          type="button"
          class="flex min-h-11 w-full items-center gap-2 rounded-sm px-1 text-left focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
          :aria-expanded="open"
          :aria-controls="id"
          @click="open = !open"
        >
          <ChevronRight
            aria-hidden="true"
            :class="[
              'size-4 shrink-0 transition-transform motion-reduce:transition-none',
              open && 'rotate-90',
            ]"
          />
          <span class="min-w-0">
            <bdi class="block font-medium break-all">{{ list.list_id }}</bdi>
            <span class="block text-sm text-muted-foreground">
              {{ t('day.list.count', list.count) }},
              {{ t('day.list.unread', { number: number(list.unread) }) }}
            </span>
          </span>
        </button>
      </h3>
      <div v-if="list.in_inbox > 0" class="flex flex-wrap gap-2">
        <UiButton
          v-if="list.open_proposals > 0"
          size="sm"
          class="max-md:h-11"
          :disabled="bulk.busy.value"
          @click="confirmAll"
        >
          <CheckCheck aria-hidden="true" />
          {{ t('day.group.confirmAll') }}
          <span class="sr-only">{{ list.list_id }}</span>
        </UiButton>
        <UiButton
          variant="outline"
          size="sm"
          class="max-md:h-11"
          :disabled="bulk.busy.value"
          @click="start('archive')"
        >
          <Archive aria-hidden="true" />
          {{ t('day.list.archiveAll') }}
          <span class="sr-only">{{ list.list_id }}</span>
        </UiButton>
        <UiButton
          variant="outline"
          size="sm"
          class="max-md:h-11"
          :disabled="bulk.busy.value"
          @click="start('mark_read')"
        >
          <MailOpen aria-hidden="true" />
          {{ t('day.list.markAllRead') }}
          <span class="sr-only">{{ list.list_id }}</span>
        </UiButton>
      </div>
      <p v-if="bulk.busy.value" role="status" class="w-full text-sm text-muted-foreground">
        {{ t('bulk.working') }}
      </p>
    </div>
    <div v-if="open" :id="id" class="border-t px-3 pb-3">
      <MessageList :date="date" :filter="{ list_id: list.list_id }" :label="list.list_id" />
    </div>
    <BulkDialog
      v-model:open="bulk.open.value"
      :plan="bulk.plan.value"
      :group="list.list_id"
      @confirm="bulk.run"
    />
  </li>
</template>
