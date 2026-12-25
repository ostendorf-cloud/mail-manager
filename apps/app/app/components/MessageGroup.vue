<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CheckCheck } from '@lucide/vue'
import type { DayList, Group } from '@mail-manager/api-client'

// One group of a day. The automatic messages show each mailing list as one entry of its own, and
// the rest below. A group reads its messages only when it has some. "Confirm all" also walks the
// lists with open proposals. The model proposes nothing for a message that needs the person, a rule
// may, and that group offers no "Confirm all".
const props = defineProps<{ date: string; group: Group; count: number; lists?: DayList[] }>()
const openLists = defineModel<string[]>('openLists', { default: () => [] })
const { t } = useI18n()
const { number } = useFormat()
const read = useMessagePageReader()
const bulk = useBulk()
const id = useId()

// The messages of lists are not part of the list of a category.
const loose = computed(() => props.count - (props.lists ?? []).reduce((sum, list) => sum + list.count, 0))
const title = computed(() => t(`group.${props.group}`))
const confirmable = computed(
  () =>
    props.group !== 'not_summarized' &&
    props.group !== 'needs_you' &&
    (loose.value > 0 || (props.lists ?? []).some((list) => list.open_proposals > 0)),
)

function toggle(listId: string, open: boolean) {
  openLists.value = open ? [...openLists.value, listId] : openLists.value.filter((value) => value !== listId)
}

function confirmAll() {
  const { date, group } = props
  void bulk.prepare(async () => {
    const messages = await walkGroup(
      (filter, cursor) => read(date, filter, batchSize, cursor),
      group,
      loose.value,
      props.lists ?? [],
    )
    return { kind: 'confirm', ...openProposals(messages) }
  }, t('bulk.nothingOpen'))
}
</script>

<template>
  <section :aria-labelledby="id" class="flex flex-col gap-3">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b pb-2">
      <h2 :id="id" class="text-lg font-semibold">
        {{ title }}
        <UiBadge variant="secondary" class="ml-1 align-middle">{{ number(count) }}</UiBadge>
      </h2>
      <UiButton
        v-if="confirmable"
        variant="outline"
        size="sm"
        class="max-md:h-11"
        :disabled="bulk.busy.value"
        @click="confirmAll"
      >
        <CheckCheck aria-hidden="true" />
        {{ t('day.group.confirmAll') }}
        <span class="sr-only">{{ title }}</span>
      </UiButton>
    </div>
    <p v-if="bulk.busy.value" role="status" class="text-sm text-muted-foreground">{{ t('bulk.working') }}</p>
    <p v-if="count === 0" class="text-sm text-muted-foreground">{{ t('day.group.empty') }}</p>
    <ul v-if="lists && lists.length > 0" :aria-label="t('day.list.label')" class="flex flex-col gap-2">
      <ListGroup
        v-for="list in lists"
        :key="list.list_id"
        :date="date"
        :list="list"
        :open="openLists.includes(list.list_id)"
        @update:open="(value) => toggle(list.list_id, value)"
      />
    </ul>
    <MessageList v-if="loose > 0" :date="date" :filter="{ category: group }" :label="title" />
    <BulkDialog v-model:open="bulk.open.value" :plan="bulk.plan.value" :group="title" @confirm="bulk.run" />
  </section>
</template>
