<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { DayAutomatic } from '@mail-manager/api-client'

// What the rules did by themselves with the mail of a day, one entry per rule.
const props = defineProps<{ date: string; entries: DayAutomatic[] }>()
const { t } = useI18n()
const id = useId()
const rules = useRulesQuery()
const mailboxes = useMailboxesQuery()

const list = computed(() =>
  props.entries.map((entry) => {
    const index = (rules.data.value ?? []).findIndex((rule) => rule.id === entry.rule_id)
    return {
      entry,
      by: entry.rule_id ?? 'deleted',
      rule: rules.data.value?.[index],
      name: index < 0 ? t('automatic.deleted') : t('automatic.rule', { number: index + 1 }),
    }
  }),
)
</script>

<template>
  <section :aria-labelledby="id" class="flex flex-col gap-3">
    <h2 :id="id" class="border-b pb-2 text-lg font-semibold">{{ t('automatic.title') }}</h2>
    <ul class="flex flex-col gap-3">
      <AutomaticEntry
        v-for="item in list"
        :key="`${date}-${item.by}`"
        :date="date"
        :entry="item.entry"
        :by="item.by"
        :name="item.name"
        :rule="item.rule"
        :mailboxes="mailboxes.data.value ?? []"
      />
    </ul>
  </section>
</template>
