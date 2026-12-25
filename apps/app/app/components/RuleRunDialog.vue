<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Rule } from '@mail-manager/api-client'

// A rule over an inbox in two steps: count, then see the number and some of the mails and confirm.
const props = defineProps<{ rule: Rule | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const { number } = useFormat()
const notify = useNotify()
const { createRuleRun, changeRuleRun } = useMutations()
const mailboxes = useMailboxesQuery()
const runs = useRuleRunsQuery()

const mailbox = ref('')
const runId = ref('')
const failure = shallowRef<unknown>(null)
const options = computed(() =>
  (mailboxes.data.value ?? [])
    .filter((box) => !props.rule?.mailbox_id || box.id === props.rule.mailbox_id)
    .map((box) => ({ value: box.id, label: box.name })),
)
const run = computed(() => runs.data.value?.find((entry) => entry.id === runId.value))
const counted = computed(() => (run.value?.state === 'preview' ? run.value : undefined))
const sample = useRuleRunSampleQuery(() => counted.value?.id ?? '')
const percent = computed(() =>
  run.value?.inbox_count ? Math.round((run.value.read_count / run.value.inbox_count) * 100) : 0,
)

watch(
  [open, options],
  ([value]) => {
    if (!value) return
    if (!options.value.some((option) => option.value === mailbox.value)) {
      mailbox.value = options.value[0]?.value ?? ''
    }
  },
  { immediate: true },
)
const stop = (id: string) => changeRuleRun.mutateAsync({ id, change: 'stop' }).catch(notify.failure)

// Each opening starts without a run. The number tells a late answer that its opening has ended.
let opening = 0
let confirming = false
// A count that is not confirmed is deleted when the dialog closes.
watch(open, (value) => {
  opening++
  // The list may not hold a new run yet, so an unknown one is stopped too.
  const state = run.value?.state ?? 'counting'
  if (!value && !confirming && runId.value && (state === 'counting' || state === 'preview')) {
    void stop(runId.value)
  }
  runId.value = ''
  confirming = false
  failure.value = null
})

async function submit() {
  if (!props.rule) return
  failure.value = null
  const asked = opening
  try {
    if (counted.value) {
      // The run goes on, so closing does not stop it from here on.
      confirming = true
      await changeRuleRun.mutateAsync({ id: counted.value.id, change: 'confirm' })
      if (asked === opening) open.value = false
      notify.success(t('rules.run.started'))
      return
    }
    const created = await createRuleRun.mutateAsync({ ruleId: props.rule.id, mailboxId: mailbox.value })
    // The count takes a while. A dialog that was closed meanwhile wants no run.
    if (asked === opening) runId.value = created.id
    else await stop(created.id)
  } catch (error) {
    if (asked !== opening) return notify.failure(error)
    confirming = false
    failure.value = error
  }
}

const label = computed(() =>
  counted.value
    ? t('rules.run.confirm', { count: number(counted.value.total_count) }, counted.value.total_count)
    : t('rules.run.count'),
)
const busy = computed(
  () =>
    createRuleRun.isLoading.value ||
    changeRuleRun.isLoading.value ||
    !mailbox.value ||
    run.value?.state === 'counting',
)
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('rules.run.title')"
    :description="t('rules.run.text')"
    :submit-label="label"
    :busy="busy"
    :failure="failure ?? runs.error.value"
    @submit="submit"
  >
    <SelectField
      v-if="!rule?.mailbox_id && !runId"
      v-model="mailbox"
      :label="t('message.mailbox')"
      :options="options"
    />
    <div v-if="run?.state === 'counting'" role="status" class="flex flex-col gap-2 text-sm">
      <p>
        {{ t('rules.run.counting', { done: number(run.read_count), total: number(run.inbox_count) }) }}
      </p>
      <UiProgress :model-value="percent" :aria-label="t('rules.run.countingLabel')" />
    </div>
    <p v-else-if="run?.state === 'done' && run.total_count === 0" role="status" class="text-sm">
      {{ t('rules.run.none') }}
    </p>
    <p v-else-if="run?.state === 'failed'" role="alert" class="text-sm text-destructive">
      {{ t(codeMessageKey(run.error_code ?? '')) }}
    </p>
    <div v-else-if="counted" class="flex min-w-0 flex-col gap-3 text-sm">
      <p role="status" class="text-base font-semibold">
        {{ t('rules.run.found', { count: number(counted.total_count) }, counted.total_count) }}
      </p>
      <p class="font-medium">{{ t('rules.run.sample') }}</p>
      <ul class="flex flex-col divide-y rounded-lg border" :aria-label="t('rules.run.sample')">
        <li v-for="(mail, index) in sample.data.value ?? []" :key="index" class="p-2 break-words">
          <bdi class="text-muted-foreground">{{ mail.sender_name || mail.sender_address }}</bdi>
          {{ ' ' }}
          <bdi>{{ mail.subject || t('message.noSubject') }}</bdi>
        </li>
      </ul>
      <p v-if="sample.error.value" role="alert" class="text-destructive">
        {{ t(errorMessageKey(sample.error.value)) }}
      </p>
    </div>
  </FormDialog>
</template>
